package handlers

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

var errAndroidStatusInventory = errors.New("invalid or incomplete Android status inventory")

func saveAndroidSyncStatuses(tx *gorm.DB, device androidSyncDevice, info *androidSyncInfo) error {
	files, err := androidSyncFileStatus(tx, device.ConfigurationID, info.Files)
	if err != nil {
		return err
	}
	apps, err := androidSyncAppStatus(tx, device.ConfigurationID, info.Applications)
	if err != nil {
		return err
	}
	return writeAndroidSyncStatuses(tx, device.ID, files, apps)
}

func writeAndroidSyncStatuses(tx *gorm.DB, deviceID int, files, apps string) error {
	return tx.Exec(`INSERT INTO devicestatuses (deviceid, configfilesstatus, applicationsstatus)
		VALUES (?, ?, ?) ON CONFLICT (deviceid) DO UPDATE
		SET configfilesstatus = EXCLUDED.configfilesstatus, applicationsstatus = EXCLUDED.applicationsstatus`,
		deviceID, files, apps).Error
}

func androidSyncFileStatus(tx *gorm.DB, configID int, files *[]*androidSyncFile) (string, error) {
	var targets []androidSyncFile
	if err := tx.Raw(`SELECT COALESCE(cf.devicepath, f.devicepath) AS path, cf.remove, f.uploadtime AS last_update
		FROM configurationfiles cf LEFT JOIN uploadedfiles f ON f.id = cf.fileid
		WHERE cf.configurationid = ?`, configID).Scan(&targets).Error; err != nil {
		return "", err
	}
	status := "UP_TO_DATE"
	for _, target := range targets {
		file, err := findAndroidSyncFile(files, target.Path)
		if err != nil {
			return "", err
		}
		if file == nil && !target.Remove {
			status = "MISSING"
			continue
		}
		matches := false
		if file != nil {
			if file.LastUpdate == nil || target.LastUpdate == nil {
				return "", errAndroidStatusInventory
			}
			older, newer := min(*file.LastUpdate, *target.LastUpdate), max(*file.LastUpdate, *target.LastUpdate)
			matches = uint64(newer)-uint64(older) <= uint64(time.Hour.Milliseconds())
		}
		if !matches && status != "MISSING" {
			status = "OTHER"
		}
	}
	return status, nil
}

func findAndroidSyncFile(files *[]*androidSyncFile, path *string) (*androidSyncFile, error) {
	if files == nil {
		return nil, errAndroidStatusInventory
	}
	for _, file := range *files {
		if file == nil || file.Path == nil {
			return nil, errAndroidStatusInventory
		}
		if path != nil && *file.Path == *path {
			return file, nil
		}
	}
	return nil, nil
}

func androidSyncAppStatus(tx *gorm.DB, configID int, apps *[]*androidSyncApp) (string, error) {
	var targets []struct {
		Package     string
		Version     *string
		Action      int
		SkipVersion bool
	}
	// The Java status query uses the selected version's URL. Split URLs are
	// available in the configuration response but absent from that status query.
	if err := tx.Raw(`SELECT a.pkg AS package, v.version, ca.action, COALESCE(cap.skipversioncheck, FALSE) AS skip_version
		FROM configurationapplications ca JOIN applicationversions v ON v.id = ca.applicationversionid
		JOIN applications a ON a.id = v.applicationid
		LEFT JOIN configurationapplicationparameters cap ON cap.applicationid = a.id AND cap.configurationid = ca.configurationid
		WHERE ca.configurationid = ? AND v.url IS NOT NULL AND a.type = 'app'`, configID).Scan(&targets).Error; err != nil {
		return "", err
	}
	status := "SUCCESS"
	for _, target := range targets {
		app, err := findAndroidSyncApp(apps, target.Package)
		if err != nil {
			return "", err
		}
		if app == nil {
			if target.Action == 1 {
				status = "FAILURE"
			}
			continue
		}
		if target.Version == nil {
			return "", errAndroidStatusInventory
		}
		mismatch := app.Version != nil && *app.Version == *target.Version
		if target.Action != 2 {
			mismatch = false
			if *target.Version != "0" && !target.SkipVersion {
				if app.Version == nil {
					return "", errAndroidStatusInventory
				}
				mismatch = compareAndroidSyncVersions(*app.Version, *target.Version) < 0
			}
		}
		if mismatch && status != "FAILURE" {
			status = "VERSION_MISMATCH"
		}
	}
	return status, nil
}

func findAndroidSyncApp(apps *[]*androidSyncApp, pkg string) (*androidSyncApp, error) {
	if apps == nil {
		return nil, errAndroidStatusInventory
	}
	for _, app := range *apps {
		if app == nil || app.Package == nil {
			return nil, errAndroidStatusInventory
		}
		if *app.Package == pkg {
			return app, nil
		}
	}
	return nil, nil
}

func androidSyncVersionParts(version string) []string {
	digits := strings.Map(func(r rune) rune {
		if r == '.' || (r >= '0' && r <= '9') {
			return r
		}
		return -1
	}, version)
	parts := strings.Split(digits, ".")
	if digits != "" {
		// Java String.split drops trailing empty parts.
		for len(parts) > 0 && parts[len(parts)-1] == "" {
			parts = parts[:len(parts)-1]
		}
	}
	return parts
}

func compareAndroidSyncVersions(installed, required string) int {
	actual, target := androidSyncVersionParts(installed), androidSyncVersionParts(required)
	for i := 0; i < min(len(actual), len(target)); i++ {
		a, actualErr := strconv.ParseInt(actual[i], 10, 32)
		b, targetErr := strconv.ParseInt(target[i], 10, 32)
		if actualErr != nil || targetErr != nil {
			return 0
		}
		if a < b {
			return -1
		}
		if a > b {
			return 1
		}
	}
	return len(actual) - len(target)
}
