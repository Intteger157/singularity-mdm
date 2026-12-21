package handlers

import (
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func LegacySaveWebApplication(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	var app legacyConsoleApplication
	if !decodeLegacyJSON(c, &app) {
		return
	}
	if app.ID < 0 || strings.TrimSpace(app.Name) == "" || app.URL == nil {
		c.Status(http.StatusBadRequest)
		return
	}
	target, err := url.Parse(*app.URL)
	if err != nil || target.Host == "" || (target.Scheme != "https" && target.Scheme != "http") {
		c.Status(http.StatusBadRequest)
		return
	}
	created := app.ID == 0
	err = database.Transaction(func(tx *gorm.DB) error {
		if err := lockLegacyCustomer(tx, user.CustomerID); err != nil {
			return err
		}
		if app.IconID != nil && *app.IconID > 0 {
			var exists bool
			if err := tx.Raw("SELECT EXISTS (SELECT 1 FROM icons WHERE id = ? AND customerid = ?)", *app.IconID, user.CustomerID).Row().Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return errLegacyConsoleScope
			}
		}
		attrs := map[string]any{"name": app.Name, "showicon": app.ShowIcon, "usekiosk": app.UseKiosk, "system": app.System,
			"runafterinstall": app.RunAfterInstall, "runatboot": app.RunAtBoot, "type": "web", "icontext": app.IconText,
			"iconid": app.IconID, "intent": app.Intent}
		if !created {
			var versionID int
			err := tx.Raw("SELECT a.latestversion FROM applications a JOIN customers owner ON owner.id = a.customerid WHERE a.id = ? AND a.customerid = ? AND a.type = 'web' AND (NOT owner.master OR ?) FOR UPDATE OF a",
				app.ID, user.CustomerID, user.SuperAdmin || !isLegacyMultiTenant(tx)).Row().Scan(&versionID)
			if err != nil {
				return errLegacyConsoleScope
			}
			if err := tx.Table("applications").Where("id = ?", app.ID).Updates(attrs).Error; err != nil {
				return err
			}
			if err := tx.Exec("UPDATE applicationversions SET url = ? WHERE id = ? AND applicationid = ?", app.URL, versionID, app.ID).Error; err != nil {
				return err
			}
			return auditLegacyConsoleMutation(c, tx, user, "update.webapp", gin.H{"id": app.ID, "name": app.Name})
		}
		attrs["customerid"] = user.CustomerID
		attrs["pkg"] = strings.ReplaceAll(uuid.NewString(), "-", "")
		id, err := insertLegacyRow(tx, "applications", attrs)
		if err != nil {
			return err
		}
		versionID, err := insertLegacyRow(tx, "applicationversions", map[string]any{"applicationid": id, "version": "0", "versioncode": 0, "url": app.URL, "split": false})
		if err != nil {
			return err
		}
		if err := tx.Exec("UPDATE applications SET latestversion = ? WHERE id = ?", versionID, id).Error; err != nil {
			return err
		}
		if err := auditLegacyConsoleMutation(c, tx, user, "update.webapp", gin.H{"id": id, "name": app.Name}); err != nil {
			return err
		}
		return legacyApplicationCatalog(tx).Where("a.id = ?", id).Take(&app).Error
	})
	if err != nil {
		writeLegacyAction(c, err, "legacy-web-app-write")
		return
	}
	if created {
		legacyPublicData(c, app)
	} else {
		legacyPublicData(c, nil)
	}
}

func isLegacyMultiTenant(tx *gorm.DB) bool {
	var multi bool
	err := tx.Raw("SELECT EXISTS (SELECT 1 FROM customers WHERE id > 1)").Row().Scan(&multi)
	return err != nil || multi
}

type legacyAppLinkInput struct {
	LegacyApplicationConfigurationLink
	Notify  bool
	Upgrade bool
}

func (commands LegacyAndroidCommands) SaveApplicationLinks(byVersion bool) func(*gin.Context, *gorm.DB, legacyConsoleAccount) {
	return func(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
		var input struct {
			ApplicationID        int
			ApplicationVersionID int
			Configurations       []legacyAppLinkInput
		}
		if !decodeLegacyJSON(c, &input) {
			return
		}
		err := commands.mutate(database, legacyCommand{MessageType: "configUpdated"}, func(tx *gorm.DB) ([]legacyCommandDevice, error) {
			if err := lockLegacyCustomer(tx, user.CustomerID); err != nil {
				return nil, err
			}
			var appID, versionID int
			var pkg string
			if byVersion {
				err := tx.Raw("SELECT a.id, v.id, a.pkg FROM applicationversions v JOIN applications a ON a.id = v.applicationid JOIN customers owner ON owner.id = a.customerid WHERE v.id = ? AND (a.customerid = ? OR owner.master)", input.ApplicationVersionID, user.CustomerID).Row().Scan(&appID, &versionID, &pkg)
				if err != nil {
					return nil, errLegacyConsoleScope
				}
			} else {
				err := tx.Raw("SELECT a.id, a.latestversion, a.pkg FROM applications a WHERE a.id = ? AND a.customerid = ?", input.ApplicationID, user.CustomerID).Row().Scan(&appID, &versionID, &pkg)
				if err != nil {
					return nil, errLegacyConsoleScope
				}
			}
			affected, notify := make([]int, 0), make([]int, 0)
			if byVersion {
				scoped := legacyConfigurationSearchQuery(tx, user, "").Select("cfg.id")
				result, err := tx.Raw("DELETE FROM configurationapplications WHERE applicationversionid = ? AND configurationid IN (?) RETURNING configurationid", versionID, scoped).Rows()
				if err != nil {
					return nil, err
				}
				for result.Next() {
					var id int
					if err := result.Scan(&id); err != nil {
						result.Close()
						return nil, err
					}
					affected = append(affected, id)
				}
				result.Close()
				if err := result.Err(); err != nil {
					return nil, err
				}
			}
			for _, link := range input.Configurations {
				if link.Action < 0 || link.Action > 2 || (link.ApplicationID != 0 && link.ApplicationID != appID) ||
					(link.Upgrade && (byVersion || link.Action != 1 || versionID <= 0)) {
					return nil, errLegacyConsoleScope
				}
				if err := lockLegacyConfiguration(tx, user, link.ConfigurationID); err != nil {
					return nil, err
				}
				affected = append(affected, link.ConfigurationID)
				if link.Notify {
					notify = append(notify, link.ConfigurationID)
				}
				if link.Action == 1 {
					var err error
					if byVersion {
						err = tx.Exec("DELETE FROM configurationapplications WHERE configurationid = ? AND applicationid = ? AND action <> 2", link.ConfigurationID, appID).Error
					} else {
						err = tx.Exec("DELETE FROM configurationapplications WHERE configurationid = ? AND applicationid IN (SELECT id FROM applications WHERE pkg = ? AND id <> ?)", link.ConfigurationID, pkg, appID).Error
					}
					if err != nil {
						return nil, err
					}
				}
				if link.Action == 0 && !byVersion {
					if link.ID != nil {
						if err := tx.Exec("DELETE FROM configurationapplications WHERE id = ? AND configurationid = ? AND applicationid = ?", *link.ID, link.ConfigurationID, appID).Error; err != nil {
							return nil, err
						}
					}
					continue
				}
				values := map[string]any{"remove": link.Action == 2, "showicon": link.ShowIcon, "action": link.Action,
					"screenorder": link.ScreenOrder, "keycode": link.KeyCode, "bottom": link.Bottom, "longtap": link.LongTap}
				if link.Upgrade {
					values["applicationversionid"] = versionID
					if link.ID == nil {
						// A repeated install may arrive before the browser reloads its new link ID.
						var ids []int
						err := tx.Table("configurationapplications").
							Where("configurationid = ? AND applicationid = ? AND action = 1", link.ConfigurationID, appID).
							Order("id").Limit(1).Pluck("id", &ids).Error
						if err != nil {
							return nil, err
						}
						if len(ids) != 0 {
							link.ID = &ids[0]
						}
					}
				}
				if !byVersion && link.ID != nil {
					result := tx.Table("configurationapplications").Where("id = ? AND configurationid = ? AND applicationid = ?", *link.ID, link.ConfigurationID, appID).Updates(values)
					if err := legacyRequireWrite(result); err != nil {
						return nil, err
					}
					continue
				}
				values["configurationid"], values["applicationid"], values["applicationversionid"] = link.ConfigurationID, appID, versionID
				if err := tx.Table("configurationapplications").Create(&values).Error; err != nil {
					return nil, err
				}
			}
			if len(affected) > 0 {
				if err := refreshLegacyKioskApps(tx, affected, true); err != nil {
					return nil, err
				}
				if err := queueAndroidStatusForConfigurations(tx, affected); err != nil {
					return nil, err
				}
			}
			action := "update.app.config"
			if byVersion {
				action = "version.config"
			}
			if err := auditLegacyConsoleMutation(c, tx, user, action, gin.H{"applicationId": appID, "applicationVersionId": versionID, "configurationIds": affected}); err != nil {
				return nil, err
			}
			return legacyCommandTargets(tx.Table("devices d").Where("d.customerid = ? AND d.configurationid IN (?)", user.CustomerID, notify))
		})
		writeLegacyAction(c, err, "legacy-application-link-write")
	}
}

func refreshLegacyKioskApps(tx *gorm.DB, ids []int, disableIfMissing bool) error {
	for _, column := range []string{"mainappid", "contentappid"} {
		statement := "UPDATE configurations cfg SET " + column + " = (SELECT ca.applicationversionid FROM configurationapplications ca JOIN applications a ON a.id = ca.applicationid WHERE ca.configurationid = cfg.id AND ca.action = 1 AND a.pkg = (SELECT original.pkg FROM applicationversions v JOIN applications original ON original.id = v.applicationid WHERE v.id = cfg." + column + ") ORDER BY ca.id LIMIT 1) WHERE cfg.id IN (?) AND cfg." + column + " IS NOT NULL"
		if err := tx.Exec(statement, ids).Error; err != nil {
			return err
		}
	}
	if disableIfMissing {
		return tx.Exec("UPDATE configurations SET kioskmode = false WHERE id IN (?) AND contentappid IS NULL", ids).Error
	}
	return nil
}

func (files LegacyFileWrites) DeleteApplication(byVersion bool) func(*gin.Context, *gorm.DB, legacyConsoleAccount) {
	return func(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
		id, ok := parseLegacyRouteID(c, "id")
		if !ok {
			return
		}
		var change *legacyFileMutation
		err := database.Transaction(func(tx *gorm.DB) error {
			if err := lockLegacyCustomer(tx, user.CustomerID); err != nil {
				return err
			}
			appID := id
			if byVersion {
				err := tx.Raw("SELECT applicationid FROM applicationversions WHERE id = ?", id).Row().Scan(&appID)
				if err != nil {
					return legacyRejection("error.application.not.found")
				}
			}
			var app legacyConsoleApplication
			err := tx.Table("applications").Where("id = ? AND customerid = ?", appID, user.CustomerID).
				Clauses(clause.Locking{Strength: "UPDATE"}).Take(&app).Error
			if err != nil {
				return errLegacyConsoleScope
			}
			customer, err := legacyFileCustomer(tx, user)
			if err != nil {
				return err
			}
			if customer.Master && !customer.SingleCustomer && !user.SuperAdmin {
				return errLegacyConsoleScope
			}
			versions := tx.Table("applicationversions v").Where("v.applicationid = ?", appID)
			if byVersion {
				versions = versions.Where("v.id = ?", id)
			}
			var rows []struct {
				ID                        int
				URL, URLArmeabi, URLArm64 *string
			}
			if err := versions.Select("v.id, v.url, v.urlarmeabi AS url_armeabi, v.urlarm64 AS url_arm64").Find(&rows).Error; err != nil {
				return err
			}
			ids := make([]int, 0, len(rows))
			for _, row := range rows {
				ids = append(ids, row.ID)
			}
			var used bool
			err = tx.Raw("SELECT EXISTS (SELECT 1 FROM configurationapplications WHERE applicationversionid IN (?) UNION ALL SELECT 1 FROM configurations WHERE mainappid IN (?) OR contentappid IN (?))", ids, ids, ids).Row().Scan(&used)
			if err != nil {
				return err
			}
			if used {
				return legacyRejection("error.application.config.reference.exists")
			}
			if byVersion {
				if len(rows) == 0 {
					return legacyRejection("error.application.not.found")
				}
				if len(rows) > 0 && app.LatestVersion != nil && *app.LatestVersion == id {
					if err := tx.Exec("UPDATE applications SET latestversion = (SELECT v.id FROM applicationversions v WHERE v.applicationid = ? AND v.id <> ? ORDER BY mdm_app_version_comparison_index(v.version) DESC, v.id LIMIT 1) WHERE id = ?", appID, id, appID).Error; err != nil {
						return err
					}
				}
				if err := tx.Exec("DELETE FROM applicationversions WHERE id = ? AND applicationid = ?", id, appID).Error; err != nil {
					return err
				}
			} else {
				if err := tx.Exec("DELETE FROM applications WHERE id = ?", appID).Error; err != nil {
					return err
				}
			}
			action := "remove.application"
			if byVersion {
				action = "remove.version"
			}
			if err := auditLegacyConsoleMutation(c, tx, user, action, gin.H{"id": id, "applicationId": appID}); err != nil {
				return err
			}
			var candidates []string
			for _, row := range rows {
				for _, link := range []*string{row.URL, row.URLArmeabi, row.URLArm64} {
					if link == nil {
						continue
					}
					name, ok := files.localApplicationFile(customer, *link)
					if !ok {
						continue
					}
					unused, err := files.unusedLegacyFilePath(tx, user, customer, 0, name)
					if err != nil {
						return err
					}
					if unused {
						candidates = append(candidates, name)
					}
				}
			}
			if len(candidates) == 0 {
				return nil
			}
			root, err := files.customerRoot(customer)
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			change = &legacyFileMutation{root: root}
			for _, name := range candidates {
				if err := change.stash(name); err != nil {
					return err
				}
			}
			return nil
		})
		if change != nil {
			change.finish(err == nil)
		}
		writeLegacyAction(c, err, "legacy-application-delete")
	}
}

func (files LegacyFileWrites) localApplicationFile(customer legacyFileCustomerRow, source string) (string, bool) {
	if files.BaseURL == "" {
		return "", false
	}
	prefixes := []string{
		androidAPKFileURL(files.BaseURL, customer.directory(), ""),
		androidConfigurationFileURL(files.BaseURL, customer.directory(), ""),
	}
	for _, prefix := range prefixes {
		if suffix, ok := strings.CutPrefix(source, prefix); ok {
			name, err := url.PathUnescape(suffix)
			return name, err == nil && validLegacyStoredPath(name)
		}
	}
	return "", false
}
