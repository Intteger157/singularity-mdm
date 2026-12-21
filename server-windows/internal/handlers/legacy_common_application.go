package handlers

import (
	"fmt"
	"path"
	"regexp"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var legacyVersionText = regexp.MustCompile(`[^0-9.]`)

func (files LegacyFileWrites) MakeApplicationCommon(c *gin.Context, database *gorm.DB, actor legacyConsoleAccount) {
	if !actor.SuperAdmin {
		androidSyncResponse(c, "error.permission.denied")
		return
	}
	id, ok := parseLegacyRouteID(c, "id")
	if !ok {
		return
	}
	var change *legacyFileMutation
	err := database.Transaction(func(tx *gorm.DB) error {
		if err := lockLegacyCustomerDirectory(tx); err != nil {
			return err
		}
		var source legacyConsoleApplication
		if err := legacyApplicationCatalog(tx).Where("a.id = ?", id).Clauses(legacyApplicationWriteLock).Take(&source).Error; err != nil {
			return err
		}
		if source.CommonApplication {
			return nil
		}
		destination, err := legacyFileCustomer(tx, actor)
		if err != nil {
			return err
		}
		if !destination.Master {
			return errLegacyConsoleScope
		}
		var apps []legacyConsoleApplication
		err = legacyApplicationCatalog(tx).Where("a.pkg = ?", source.Pkg).
			Order(fmt.Sprintf("owner.master DESC, a.id = %d DESC, a.id", id)).
			Clauses(legacyApplicationWriteLock).Find(&apps).Error
		if err != nil {
			return err
		}
		commonID := 0
		for _, app := range apps {
			if app.CommonApplication {
				if commonID != 0 || app.CustomerID != actor.CustomerID {
					return legacyRejection("error.duplicate.application")
				}
				commonID = app.ID
			}
		}
		if commonID == 0 {
			fields := legacyApplicationFields(source)
			fields["customerid"], fields["pkg"], fields["type"], fields["iconid"] = actor.CustomerID, source.Pkg, source.Type, nil
			commonID, err = insertLegacyRow(tx, "applications", fields)
			if err != nil {
				return err
			}
		}
		byVersion := map[string]legacyConsoleApplicationVersion{}
		for _, app := range apps {
			var versions []legacyConsoleApplicationVersion
			if err := tx.Table("applicationversions").Where("applicationid = ?", app.ID).Order("id").Find(&versions).Error; err != nil {
				return err
			}
			owner, err := legacyFileCustomer(tx, legacyConsoleAccount{CustomerID: app.CustomerID})
			if err != nil {
				return err
			}
			for _, version := range versions {
				key := legacyVersionText.ReplaceAllString(version.Version, "")
				if key == "" {
					key = version.Version
				}
				target, exists := byVersion[key]
				if app.ID == commonID {
					if !exists {
						byVersion[key] = version
					}
					continue
				}
				if !exists {
					target = version
					target.ID, target.ApplicationID = 0, commonID
					for _, link := range []**string{&target.URL, &target.URLArmeabi, &target.URLArm64} {
						if err := files.copyLegacyCommonAPK(owner, destination, link, &change); err != nil {
							return err
						}
					}
					fields, err := legacyApplicationVersionFields(target)
					if err != nil {
						return err
					}
					fields["applicationid"] = commonID
					target.ID, err = insertLegacyRow(tx, "applicationversions", fields)
					if err != nil {
						return err
					}
					byVersion[key] = target
				} else if target.Split && version.Split {
					for _, pair := range []struct {
						column string
						old    **string
						link   *string
					}{{"urlarmeabi", &target.URLArmeabi, version.URLArmeabi}, {"urlarm64", &target.URLArm64, version.URLArm64}} {
						if *pair.old != nil || pair.link == nil {
							continue
						}
						*pair.old = pair.link
						if err := files.copyLegacyCommonAPK(owner, destination, pair.old, &change); err != nil {
							return err
						}
						if err := tx.Table("applicationversions").Where("id = ?", target.ID).Update(pair.column, *pair.old).Error; err != nil {
							return err
						}
					}
					byVersion[key] = target
				}
				if err := replaceLegacyCommonVersionRefs(tx, app.ID, version.ID, commonID, target.ID); err != nil {
					return err
				}
			}
			if app.ID != commonID {
				if err := replaceLegacyCommonAppRefs(tx, app.ID, commonID); err != nil {
					return err
				}
				if err := tx.Exec("DELETE FROM applications WHERE id = ?", app.ID).Error; err != nil {
					return err
				}
			}
		}
		if _, err := legacyLatestAPKVersion(tx, commonID); err != nil {
			return err
		}
		return auditLegacyConsoleMutation(c, tx, actor, "share.application", gin.H{"id": id, "commonId": commonID, "pkg": source.Pkg})
	})
	if change != nil {
		change.finish(err == nil)
	}
	writeLegacyAction(c, err, "legacy-application-common")
}

func (files LegacyFileWrites) copyLegacyCommonAPK(owner, destination legacyFileCustomerRow, link **string, change **legacyFileMutation) error {
	if *link == nil {
		return nil
	}
	name, local := files.localApplicationFile(owner, **link)
	if !local {
		return nil
	}
	root, err := files.customerRoot(owner)
	if err != nil {
		return err
	}
	defer root.Close()
	file, err := openLegacyRegular(root, name)
	if err != nil {
		return err
	}
	defer file.Close()
	if *change == nil {
		destRoot, err := files.ensureCustomerRoot(destination)
		if err != nil {
			return err
		}
		*change = &legacyFileMutation{root: destRoot}
	}
	name = path.Join("shared", owner.directory(), name)
	// Each migrated file gets its own URL so existing APKs cannot be replaced.
	name = path.Join(path.Dir(name), uuid.NewString()+"-"+path.Base(name))
	if err := (*change).install(name, file, false); err != nil {
		return err
	}
	url := androidAPKFileURL(files.BaseURL, destination.directory(), name)
	*link = &url
	return nil
}

func replaceLegacyCommonVersionRefs(tx *gorm.DB, sourceApp, sourceVersion, destApp, destVersion int) error {
	err := tx.Exec(`UPDATE configurationapplications SET applicationid = ?, applicationversionid = ?
		WHERE applicationid = ? AND applicationversionid = ?`, destApp, destVersion, sourceApp, sourceVersion).Error
	if err != nil {
		return err
	}
	for _, column := range []string{"mainappid", "contentappid"} {
		if err := tx.Exec("UPDATE configurations SET "+column+" = ? WHERE "+column+" = ?", destVersion, sourceVersion).Error; err != nil {
			return err
		}
	}
	return nil
}

func replaceLegacyCommonAppRefs(tx *gorm.DB, sourceApp, destApp int) error {
	for _, table := range []string{"configurationapplicationsettings", "deviceapplicationsettings"} {
		if err := tx.Exec("UPDATE "+table+" SET applicationid = ? WHERE applicationid = ?", destApp, sourceApp).Error; err != nil {
			return err
		}
	}
	var logRules bool
	if err := tx.Raw("SELECT to_regclass('plugin_devicelog_settings_rules') IS NOT NULL").Row().Scan(&logRules); err != nil {
		return err
	}
	if logRules {
		if err := tx.Exec("UPDATE plugin_devicelog_settings_rules SET applicationid = ? WHERE applicationid = ?", destApp, sourceApp).Error; err != nil {
			return err
		}
	}
	if err := tx.Exec(`INSERT INTO configurationapplicationparameters (configurationid, applicationid, skipversioncheck)
		SELECT configurationid, ?, skipversioncheck FROM configurationapplicationparameters WHERE applicationid = ?
		ON CONFLICT (configurationid, applicationid) DO NOTHING`, destApp, sourceApp).Error; err != nil {
		return err
	}
	if err := tx.Exec("DELETE FROM configurationapplicationparameters WHERE applicationid = ?", sourceApp).Error; err != nil {
		return err
	}
	return queueAndroidStatusForApplication(tx, destApp)
}
