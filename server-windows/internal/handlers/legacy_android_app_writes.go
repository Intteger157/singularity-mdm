package handlers

import (
	"crypto/md5"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var legacyApplicationWriteLock = clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "a"}}

func legacyApplicationFields(app legacyConsoleApplication) map[string]any {
	return map[string]any{
		"name": app.Name, "showicon": app.ShowIcon, "usekiosk": app.UseKiosk, "system": app.System,
		"runafterinstall": app.RunAfterInstall, "runatboot": app.RunAtBoot,
		"icontext": app.IconText, "iconid": app.IconID, "intent": app.Intent,
	}
}

func insertLegacyAndroidApplication(tx *gorm.DB, user legacyConsoleAccount, app legacyConsoleApplication, version string) (int, error) {
	if err := checkLegacyApplicationPackage(tx, user, app, version); err != nil {
		return 0, err
	}
	attrs := legacyApplicationFields(app)
	attrs["customerid"], attrs["pkg"], attrs["type"] = user.CustomerID, app.Pkg, "app"
	return insertLegacyRow(tx, "applications", attrs)
}

func checkLegacyApplicationPackage(tx *gorm.DB, user legacyConsoleAccount, app legacyConsoleApplication, version string) error {
	if len(app.Pkg) > 100 || !legacyAndroidPackage.MatchString(app.Pkg) {
		return legacyRejection("error.internal.server")
	}
	var duplicate bool
	err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM applications a JOIN customers owner ON owner.id = a.customerid
		JOIN applicationversions v ON v.applicationid = a.id
		WHERE a.id <> ? AND a.pkg = ? AND v.version = ? AND (a.customerid = ? OR owner.master))`,
		app.ID, app.Pkg, version, user.CustomerID).Row().Scan(&duplicate)
	if err != nil {
		return err
	}
	if duplicate {
		return legacyRejection("error.duplicate.application")
	}
	return nil
}

type legacyAPKFileWrite struct {
	change *legacyFileMutation
	token  string
}

func (write *legacyAPKFileWrite) finish(files LegacyFileWrites, user legacyConsoleAccount, committed bool) {
	if write.change != nil {
		write.change.finish(committed)
	}
	if committed && write.token != "" {
		root, err := files.uploadRoot(user)
		if err == nil {
			defer root.Close()
			_ = root.Remove(write.token)
			_ = root.Remove(path.Dir(write.token))
		}
	}
}

func (files LegacyFileWrites) installLegacyAPK(tx *gorm.DB, user legacyConsoleAccount, name string,
	input io.ReadSeeker, write *legacyAPKFileWrite) (string, string, error) {
	customer, err := legacyFileCustomer(tx, user)
	if err != nil {
		return "", "", err
	}
	if err := checkLegacyStoredPath(tx, user, customer, name); err != nil {
		return "", "", err
	}
	root, err := files.ensureCustomerRoot(customer)
	if err != nil {
		return "", "", err
	}
	write.change = &legacyFileMutation{root: root}
	checksum := sha256.New()
	if err := write.change.install(name, io.TeeReader(input, checksum), false); err != nil {
		if !errors.Is(err, fs.ErrExist) {
			return "", "", err
		}
		// Idempotent retries can reuse the same file. A different APK with
		// the same filename must never silently change already published URLs.
		current, err := openLegacyRegular(root, name)
		if err != nil {
			return "", "", err
		}
		defer current.Close()
		existing := sha256.New()
		if _, err := io.Copy(existing, current); err != nil {
			return "", "", err
		}
		if _, err := input.Seek(0, io.SeekStart); err != nil {
			return "", "", err
		}
		checksum.Reset()
		if _, err := io.Copy(checksum, input); err != nil {
			return "", "", err
		}
		if subtle.ConstantTimeCompare(existing.Sum(nil), checksum.Sum(nil)) != 1 {
			return "", "", legacyRejection("error.duplicate.file")
		}
	}
	return androidAPKFileURL(files.BaseURL, customer.directory(), name), base64.URLEncoding.EncodeToString(checksum.Sum(nil)), nil
}

func (files LegacyFileWrites) applyLegacyUploadedAPK(tx *gorm.DB, user legacyConsoleAccount, version *legacyConsoleApplicationVersion,
	pkg string, write *legacyAPKFileWrite) (string, error) {
	if version.FilePath == nil || *version.FilePath == "" {
		return pkg, nil
	}
	token := *version.FilePath
	file, err := files.OpenUpload(user, token)
	if err != nil {
		return "", errLegacyConsoleScope
	}
	defer file.Close()
	details, err := readLegacyAPK(file, token)
	if err != nil {
		return "", err
	}
	if pkg != "" && details.Pkg != pkg {
		return "", legacyRejection("error.application.version.pkg.mismatch")
	}
	version.Version, version.VersionCode = details.Version, details.VersionCode
	link, checksum, err := files.installLegacyAPK(tx, user, path.Base(token), file, write)
	if err != nil {
		return "", err
	}
	write.token = token
	if version.Arch != nil && *version.Arch != "" {
		version.Split, version.URL, version.APKHash = true, nil, nil
		switch *version.Arch {
		case "armeabi":
			version.URLArmeabi = &link
		case "arm64":
			version.URLArm64 = &link
		default:
			return "", legacyRejection("error.internal.server")
		}
	} else {
		version.Split, version.URL, version.APKHash = false, &link, &checksum
	}
	version.FilePath = nil
	return details.Pkg, nil
}

func legacyApplicationVersionFields(version legacyConsoleApplicationVersion) (map[string]any, error) {
	if strings.TrimSpace(version.Version) == "" || len(version.Version) > 50 || version.VersionCode < 0 {
		return nil, legacyRejection("error.internal.server")
	}
	for _, field := range []**string{&version.URL, &version.URLArmeabi, &version.URLArm64} {
		if *field == nil {
			continue
		}
		raw := strings.TrimSpace(**field)
		if raw == "" {
			*field = nil
			continue
		}
		link, err := url.Parse(raw)
		if err != nil || link.User != nil || len(raw) > 500 ||
			!((link.Scheme == "https" || link.Scheme == "http") && link.Host != "" ||
				link.Scheme == "" && link.Host == "" && strings.HasPrefix(link.Path, "/files/")) {
			return nil, legacyRejection("error.internal.server")
		}
	}
	return map[string]any{
		"version": version.Version, "versioncode": version.VersionCode, "url": version.URL,
		"urlarmeabi": version.URLArmeabi, "urlarm64": version.URLArm64, "split": version.Split, "apkhash": version.APKHash,
	}, nil
}

func saveLegacyAPKVersion(tx *gorm.DB, version *legacyConsoleApplicationVersion, uploaded bool) error {
	var previous legacyConsoleApplicationVersion
	query := tx.Table("applicationversions").Where("applicationid = ?", version.ApplicationID)
	if version.ID > 0 {
		if err := query.Where("id = ?", version.ID).Take(&previous).Error; err != nil {
			return err
		}
	} else {
		if err := query.Where("version = ?", version.Version).Limit(1).Find(&previous).Error; err != nil {
			return err
		}
		version.ID = previous.ID
		if version.Split && previous.Split {
			if version.URLArmeabi == nil {
				version.URLArmeabi = previous.URLArmeabi
			}
			if version.URLArm64 == nil {
				version.URLArm64 = previous.URLArm64
			}
		}
	}
	var conflict bool
	err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM applicationversions
		WHERE applicationid = ? AND id <> ? AND (version = ? OR (? <> 0 AND versioncode = ?)))`,
		version.ApplicationID, version.ID, version.Version, version.VersionCode, version.VersionCode).Row().Scan(&conflict)
	if err != nil {
		return err
	}
	if conflict {
		return legacyRejection("error.duplicate.application")
	}
	if !uploaded {
		version.APKHash = nil
		if version.URL != nil && previous.URL != nil && *version.URL == *previous.URL {
			version.APKHash = previous.APKHash
		}
	}
	fields, err := legacyApplicationVersionFields(*version)
	if err != nil {
		return err
	}
	if version.ID == 0 {
		fields["applicationid"] = version.ApplicationID
		version.ID, err = insertLegacyRow(tx, "applicationversions", fields)
		return err
	}
	return tx.Table("applicationversions").Where("id = ? AND applicationid = ?", version.ID, version.ApplicationID).Updates(fields).Error
}

func legacyLatestAPKVersion(tx *gorm.DB, appID int) (int, error) {
	var id int
	err := tx.Raw(`UPDATE applications SET latestversion = (
		SELECT v.id FROM applicationversions v WHERE v.applicationid = applications.id
		ORDER BY mdm_app_version_comparison_index(v.version) DESC, v.id LIMIT 1)
		WHERE id = ? RETURNING latestversion`, appID).Row().Scan(&id)
	return id, err
}

func (files LegacyFileWrites) SaveAndroidApplication(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	var app legacyConsoleApplication
	if !decodeLegacyJSON(c, &app) {
		return
	}
	if app.ID < 0 || strings.TrimSpace(app.Name) == "" || len(app.Name) > 100 {
		c.Status(http.StatusBadRequest)
		return
	}
	version := legacyConsoleApplicationVersion{URL: app.URL, URLArmeabi: app.URLArmeabi, URLArm64: app.URLArm64,
		Split: app.Split, Arch: app.Arch, FilePath: app.FilePath, VersionCode: app.VersionCode}
	if app.Version != nil {
		version.Version = *app.Version
	}
	created := app.ID == 0
	var write legacyAPKFileWrite
	err := database.Transaction(func(tx *gorm.DB) error {
		if err := lockLegacyCustomer(tx, user.CustomerID); err != nil {
			return err
		}
		if app.IconID != nil && *app.IconID > 0 {
			var exists bool
			if err := tx.Raw("SELECT EXISTS (SELECT 1 FROM icons WHERE id = ? AND customerid = ?)",
				*app.IconID, user.CustomerID).Row().Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return errLegacyConsoleScope
			}
		}
		if created {
			pkg, err := files.applyLegacyUploadedAPK(tx, user, &version, "", &write)
			if err != nil {
				return err
			}
			if pkg != "" {
				app.Pkg = pkg
			}
			app.ID, err = insertLegacyAndroidApplication(tx, user, app, version.Version)
			if err != nil {
				return err
			}
			version.ApplicationID = app.ID
			if err := saveLegacyAPKVersion(tx, &version, write.token != ""); err != nil {
				return err
			}
			if _, err := legacyLatestAPKVersion(tx, app.ID); err != nil {
				return err
			}
		} else {
			var current legacyConsoleApplication
			if err := legacyApplicationCatalog(tx).Where("a.id = ? AND a.customerid = ? AND a.type = 'app'", app.ID, user.CustomerID).
				Clauses(legacyApplicationWriteLock).Take(&current).Error; err != nil {
				return err
			}
			if current.CommonApplication && !user.SuperAdmin && isLegacyMultiTenant(tx) {
				return legacyRejection("error.common.application.access.prohibited")
			}
			fields := legacyApplicationFields(app)
			if app.Pkg != "" && app.Pkg != current.Pkg {
				if err := checkLegacyApplicationPackage(tx, user, app, *current.Version); err != nil {
					return err
				}
				fields["pkg"] = app.Pkg
			}
			if err := tx.Table("applications").Where("id = ?", app.ID).Updates(fields).Error; err != nil {
				return err
			}
			if app.URL != nil && !current.Split {
				version.ID, version.ApplicationID, version.Version, version.VersionCode = *current.LatestVersion, app.ID, *current.Version, current.VersionCode
				version.Split, version.URLArmeabi, version.URLArm64 = false, nil, nil
				if err := saveLegacyAPKVersion(tx, &version, false); err != nil {
					return err
				}
			}
			if err := queueAndroidStatusForApplication(tx, app.ID); err != nil {
				return err
			}
		}
		if err := auditLegacyConsoleMutation(c, tx, user, "update.application", gin.H{"id": app.ID, "name": app.Name}); err != nil {
			return err
		}
		return legacyApplicationCatalog(tx).Where("a.id = ?", app.ID).Take(&app).Error
	})
	write.finish(files, user, err == nil)
	if err != nil {
		writeLegacyAction(c, err, "legacy-android-application")
		return
	}
	if created {
		legacyPublicData(c, app)
	} else {
		legacyPublicData(c, nil)
	}
}

func (files LegacyFileWrites) SaveAndroidVersion(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	var version legacyConsoleApplicationVersion
	if !decodeLegacyJSON(c, &version) {
		return
	}
	if version.ID < 0 || version.ApplicationID <= 0 {
		c.Status(http.StatusBadRequest)
		return
	}
	created := version.ID == 0
	var write legacyAPKFileWrite
	err := database.Transaction(func(tx *gorm.DB) error {
		if err := lockLegacyCustomer(tx, user.CustomerID); err != nil {
			return err
		}
		var app legacyConsoleApplication
		err := legacyApplicationCatalog(tx).Clauses(legacyApplicationWriteLock).
			Where("a.id = ? AND a.customerid = ? AND a.type = 'app'", version.ApplicationID, user.CustomerID).Take(&app).Error
		if err != nil {
			return err
		}
		if app.CommonApplication && !user.SuperAdmin && isLegacyMultiTenant(tx) {
			return legacyRejection("error.common.application.access.prohibited")
		}
		if _, err := files.applyLegacyUploadedAPK(tx, user, &version, app.Pkg, &write); err != nil {
			return err
		}
		if err := saveLegacyAPKVersion(tx, &version, write.token != ""); err != nil {
			return err
		}
		latest, err := legacyLatestAPKVersion(tx, app.ID)
		if err != nil {
			return err
		}
		if latest != *app.LatestVersion || (created && latest == version.ID) {
			if err := autoUpdateLegacyAppVersion(tx, app.ID, latest); err != nil {
				return err
			}
		}
		if err := queueAndroidStatusForApplication(tx, app.ID); err != nil {
			return err
		}
		return auditLegacyConsoleMutation(c, tx, user, "update.version", gin.H{"id": version.ID, "applicationId": app.ID, "version": version.Version})
	})
	write.finish(files, user, err == nil)
	if err != nil {
		writeLegacyAction(c, err, "legacy-android-version")
		return
	}
	if created {
		legacyPublicData(c, version)
	} else {
		legacyPublicData(c, nil)
	}
}

func autoUpdateLegacyAppVersion(tx *gorm.DB, appID, latest int) error {
	if err := tx.Exec(`UPDATE configurationapplications ca SET applicationversionid = ?
		WHERE ca.applicationid = ? AND ca.action <> 2 AND EXISTS (
			SELECT 1 FROM configurations cfg WHERE cfg.id = ca.configurationid AND cfg.autoupdate)`, latest, appID).Error; err != nil {
		return err
	}
	for _, column := range []string{"mainappid", "contentappid"} {
		if err := tx.Exec("UPDATE configurations SET "+column+" = ? WHERE autoupdate AND "+column+
			" IN (SELECT id FROM applicationversions WHERE applicationid = ?)", latest, appID).Error; err != nil {
			return err
		}
	}
	return nil
}

func (files LegacyFileWrites) DeviceApplicationUpload(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if secret == "" {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, legacyUploadLimit)
		if err := c.Request.ParseMultipartForm(1 << 20); err != nil {
			c.Status(http.StatusBadRequest)
			return
		}
		defer c.Request.MultipartForm.RemoveAll()
		var req struct {
			legacyConsoleApplication
			DeviceID, Hash, LocalPath, FileName string
		}
		if raw := c.Request.FormValue("app"); len(raw) > 8192 || json.Unmarshal([]byte(raw), &req) != nil {
			c.Status(http.StatusBadRequest)
			return
		}
		req.DeviceID = strings.TrimSuffix(req.DeviceID, "\"")
		req.Hash = strings.TrimSuffix(req.Hash, "\"")
		if req.DeviceID == "" || strings.TrimSpace(req.Name) == "" || len(req.Name) > 100 ||
			len(req.Pkg) > 100 || !legacyAndroidPackage.MatchString(req.Pkg) || req.Version == nil {
			androidSyncResponse(c, "error.params.missing")
			return
		}
		digest := md5.Sum([]byte(req.DeviceID + secret))
		if subtle.ConstantTimeCompare([]byte(strings.ToLower(req.Hash)), []byte(hex.EncodeToString(digest[:]))) != 1 {
			androidSyncResponse(c, "Invalid hash")
			return
		}
		database := legacyRequestDB(c)
		if database == nil {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		input, header, err := c.Request.FormFile("file")
		if err != nil && !errors.Is(err, http.ErrMissingFile) {
			c.Status(http.StatusBadRequest)
			return
		}
		if input != nil {
			defer input.Close()
		}
		var write legacyAPKFileWrite
		var user legacyConsoleAccount
		err = database.Transaction(func(tx *gorm.DB) error {
			device, err := lookupCurrentAndroidDevice(tx, req.DeviceID)
			if err != nil {
				return err
			}
			user.CustomerID = device.CustomerID
			if err := lockLegacyCustomer(tx, user.CustomerID); err != nil {
				return err
			}
			req.ID = 0
			req.IconID, req.IconText, req.Intent = nil, nil, nil
			appID, err := insertLegacyAndroidApplication(tx, user, req.legacyConsoleApplication, *req.Version)
			if err != nil {
				return err
			}
			version := legacyConsoleApplicationVersion{ApplicationID: appID, Version: *req.Version}
			if input != nil {
				if !validLegacyStoredPath(req.LocalPath) || !validLegacyStoredPath(req.FileName) ||
					path.Base(req.FileName) != req.FileName || !isLegacyAPK(req.FileName) {
					return errLegacyConsoleScope
				}
				details, err := inspectLegacyAPK(input, header.Size, req.FileName)
				if err != nil {
					return err
				}
				if details.Pkg != req.Pkg || details.Version != *req.Version {
					return legacyRejection("error.application.version.pkg.mismatch")
				}
				version.VersionCode = details.VersionCode
				if err := files.checkFileQuota(tx, user, header.Size); err != nil {
					return err
				}
				link, hash, err := files.installLegacyAPK(tx, user, path.Join(req.LocalPath, req.FileName), input, &write)
				if err != nil {
					return err
				}
				version.URL, version.APKHash = &link, &hash
			}
			if err := saveLegacyAPKVersion(tx, &version, input != nil); err != nil {
				return err
			}
			_, err = legacyLatestAPKVersion(tx, appID)
			return err
		})
		write.finish(files, user, err == nil)
		writeLegacyAction(c, err, "legacy-device-application-upload")
	}
}
