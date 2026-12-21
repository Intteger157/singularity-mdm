package handlers

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type LegacyUpdates struct {
	Files   LegacyFileWrites
	Catalog string
}

type legacyUpdateEntry struct {
	Pkg                 string `json:"pkg"`
	Version             string `json:"version"`
	URL                 string `json:"url"`
	Name                string `json:"name"`
	CurrentVersion      string `json:"currentVersion"`
	Downloaded          bool   `json:"downloaded"`
	Outdated            bool   `json:"outdated"`
	UpdateDisabled      bool   `json:"updateDisabled"`
	UpdateDisableReason string `json:"updateDisableReason"`
}

type legacyUpdateRelease struct {
	legacyUpdateEntry
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
}

type legacyAvailableUpdate struct {
	release legacyUpdateRelease
	appID   int
	oldID   int
}

func (updates LegacyUpdates) available(database *gorm.DB, user legacyConsoleAccount, root *os.Root) ([]legacyAvailableUpdate, error) {
	file, err := openLegacyRegular(root, "manifest.json")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	const maxManifestBytes = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(file, maxManifestBytes+1))
	if err != nil || len(raw) > maxManifestBytes {
		return nil, legacyRejection("error.internal.server")
	}
	var manifest []legacyUpdateRelease
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, err
	}
	if len(manifest) > 100 {
		return nil, legacyRejection("error.internal.server")
	}
	result := make([]legacyAvailableUpdate, 0, len(manifest))
	for _, entry := range manifest {
		item, show, err := resolveLegacyUpdate(database, user, entry)
		if err != nil {
			return nil, err
		}
		if show {
			result = append(result, item)
		}
	}
	return result, nil
}

func resolveLegacyUpdate(database *gorm.DB, user legacyConsoleAccount, entry legacyUpdateRelease) (legacyAvailableUpdate, bool, error) {
	// Web and server updates are installed through the deployment image.
	entry.CurrentVersion, entry.Name, entry.URL = "", "", ""
	entry.UpdateDisableReason, entry.UpdateDisabled, entry.Outdated, entry.Downloaded = "", false, false, false
	item := legacyAvailableUpdate{release: entry}
	disable := func(reason string) (legacyAvailableUpdate, bool, error) {
		item.release.UpdateDisabled, item.release.UpdateDisableReason = true, reason
		return item, true, nil
	}
	if entry.Pkg == "web" {
		item.release.Name = "Web panel"
		return disable("custom")
	}
	var apps []legacyConsoleApplication
	err := legacyApplicationCatalog(database).Where("a.pkg = ? AND a.customerid = ? AND a.type = 'app'", entry.Pkg, user.CustomerID).
		Limit(2).Find(&apps).Error
	if err != nil {
		return item, false, err
	}
	if len(apps) != 1 {
		if entry.Pkg != "com.hmdm.launcher" {
			return item, false, nil
		}
		if len(apps) == 0 {
			return disable("not_master")
		}
		item.release.Name = apps[0].Name
		return disable("multiple")
	}
	app := apps[0]
	item.appID, item.release.Name = app.ID, app.Name
	var current legacyConsoleApplicationVersion
	err = database.Table("applicationversions v").
		Where(`v.applicationid = ? AND (EXISTS (SELECT 1 FROM configurationapplications ca WHERE ca.applicationversionid = v.id)
			OR EXISTS (SELECT 1 FROM configurations cfg WHERE v.id IN (cfg.mainappid, cfg.contentappid)))`, app.ID).
		Order("mdm_app_version_comparison_index(v.version) DESC, v.id").Limit(1).Find(&current).Error
	if err != nil {
		return item, false, err
	}
	if current.ID == 0 {
		if entry.Pkg == "com.hmdm.launcher" {
			return disable("error")
		}
		return item, false, nil
	}
	item.oldID, item.release.CurrentVersion = current.ID, current.Version
	hash, hashErr := hex.DecodeString(entry.SHA256)
	if !validLegacyStoredPath(entry.File) || path.Base(entry.File) != entry.File ||
		!isLegacyAPK(entry.File) || hashErr != nil || len(hash) != sha256.Size || entry.Version == "" || len(entry.Version) > 50 {
		return disable("download")
	}
	var published legacyConsoleApplicationVersion
	err = database.Table("applicationversions").Where("applicationid = ? AND version = ?", app.ID, entry.Version).
		Limit(1).Find(&published).Error
	if err != nil {
		return item, false, err
	}
	if published.ID > 0 && published.URL != nil && published.APKHash != nil {
		item.release.URL, item.release.Downloaded = *published.URL, true
	}
	err = database.Raw("SELECT mdm_app_version_comparison_index(?) > mdm_app_version_comparison_index(?)",
		entry.Version, current.Version).Row().Scan(&item.release.Outdated)
	return item, true, err
}

func (updates LegacyUpdates) Check(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	if !user.SuperAdmin {
		androidSyncResponse(c, "error.permission.denied")
		return
	}
	if updates.Catalog == "" {
		legacyCapability(c, false)
		return
	}
	root, err := os.OpenRoot(updates.Catalog)
	if err != nil {
		legacyPublicResult(c, err, "legacy-update-check")
		return
	}
	defer root.Close()
	available, err := updates.available(database, user, root)
	if err != nil {
		legacyPublicResult(c, err, "legacy-update-check")
		return
	}
	result := make([]legacyUpdateEntry, 0, len(available))
	for _, item := range available {
		result = append(result, item.release.legacyUpdateEntry)
	}
	legacyPublicData(c, result)
}

func (updates LegacyUpdates) Apply(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	if !user.SuperAdmin {
		androidSyncResponse(c, "error.permission.denied")
		return
	}
	if updates.Catalog == "" {
		legacyCapability(c, false)
		return
	}
	var request struct {
		Updates []legacyUpdateEntry
		Update  bool
	}
	if !decodeLegacyJSON(c, &request) {
		return
	}
	if len(request.Updates) > 100 {
		c.Status(http.StatusBadRequest)
		return
	}
	root, err := os.OpenRoot(updates.Catalog)
	if err != nil {
		legacyPublicResult(c, err, "legacy-update-apply")
		return
	}
	defer root.Close()
	available, err := updates.available(database, user, root)
	if err != nil {
		legacyPublicResult(c, err, "legacy-update-apply")
		return
	}
	for i := range request.Updates {
		requested := &request.Updates[i]
		if !requested.Outdated || requested.UpdateDisabled {
			continue
		}
		found := false
		for _, item := range available {
			if item.release.Pkg != requested.Pkg || item.release.Version != requested.Version {
				continue
			}
			found = true
			*requested = item.release.legacyUpdateEntry
			if requested.Outdated && !requested.UpdateDisabled {
				err := updates.applyRelease(c, database, user, root, &item, request.Update)
				if err != nil {
					requested.UpdateDisabled, requested.UpdateDisableReason = true, "download"
				} else {
					*requested = item.release.legacyUpdateEntry
				}
			}
			break
		}
		if !found {
			requested.UpdateDisabled, requested.UpdateDisableReason = true, "download"
		}
	}
	legacyPublicData(c, request.Updates)
}

func (updates LegacyUpdates) applyRelease(c *gin.Context, database *gorm.DB, user legacyConsoleAccount, root *os.Root,
	item *legacyAvailableUpdate, activate bool) error {
	var write legacyAPKFileWrite
	err := database.Transaction(func(tx *gorm.DB) error {
		if err := lockLegacyCustomer(tx, user.CustomerID); err != nil {
			return err
		}
		current, show, err := resolveLegacyUpdate(tx, user, item.release)
		if err != nil {
			return err
		}
		if !show || current.appID != item.appID || current.release.UpdateDisabled || !current.release.Outdated {
			return errors.New("release is no longer available")
		}
		*item = current
		file, err := openLegacyRegular(root, item.release.File)
		if err != nil {
			return err
		}
		defer file.Close()
		expected, err := hex.DecodeString(item.release.SHA256)
		if err != nil {
			return err
		}
		digest := sha256.New()
		size, err := io.Copy(digest, io.LimitReader(file, legacyUploadLimit+1))
		if err != nil || size > legacyUploadLimit || subtle.ConstantTimeCompare(digest.Sum(nil), expected) != 1 {
			return errors.New("release checksum does not match")
		}
		details, err := readLegacyAPK(file, item.release.File)
		if err != nil {
			return err
		}
		if details.Pkg != item.release.Pkg || details.Version != item.release.Version || details.Arch != nil {
			return errors.New("release must be a matching universal APK")
		}
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			return err
		}
		if err := updates.Files.checkFileQuota(tx, user, size); err != nil {
			return err
		}
		link, hash, err := updates.Files.installLegacyAPK(tx, user, item.release.File, file, &write)
		if err != nil {
			return err
		}
		version := legacyConsoleApplicationVersion{ApplicationID: item.appID, Version: details.Version, VersionCode: details.VersionCode,
			URL: &link, APKHash: &hash}
		if err := saveLegacyAPKVersion(tx, &version, true); err != nil {
			return err
		}
		if _, err := legacyLatestAPKVersion(tx, item.appID); err != nil {
			return err
		}
		item.release.URL, item.release.Downloaded = link, true
		if activate {
			err := replaceLegacyCommonVersionRefs(tx, item.appID, item.oldID, item.appID, version.ID)
			if err != nil {
				return err
			}
			if err := queueAndroidStatusForApplication(tx, item.appID); err != nil {
				return err
			}
			item.release.CurrentVersion, item.release.Outdated = version.Version, false
		}
		return auditLegacyConsoleMutation(c, tx, user, "update.release", gin.H{"id": item.appID, "version": version.Version, "activate": activate})
	})
	write.finish(updates.Files, user, err == nil)
	return err
}
