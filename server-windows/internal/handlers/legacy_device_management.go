package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type legacyDeviceChange struct {
	ID              int
	IDs             []int
	Number          string
	ConfigurationID int
	IMEI            *string
	Phone           *string
	Description     *string
	Custom1         *string
	Custom2         *string
	Custom3         *string
	Groups          []legacyNamedItem
	Action          string
}

func (commands LegacyAndroidCommands) SaveDevice(fastSearchChars int) func(*gin.Context, *gorm.DB, legacyConsoleAccount) {
	return func(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
		var input legacyDeviceChange
		if !decodeLegacyJSON(c, &input) {
			return
		}
		if input.ConfigurationID < 1 || input.ID < 0 || (input.IDs == nil && strings.TrimSpace(input.Number) == "") {
			c.Status(http.StatusBadRequest)
			return
		}
		err := commands.mutate(database, legacyCommand{MessageType: "configUpdated"}, func(tx *gorm.DB) ([]legacyCommandDevice, error) {
			if err := lockLegacyCustomer(tx, user.CustomerID); err != nil {
				return nil, err
			}
			var configID int
			err := legacyConfigurationSearchQuery(tx, user, "").Select("cfg.id").Where("cfg.id = ?", input.ConfigurationID).
				Clauses(clause.Locking{Strength: "KEY SHARE", Table: clause.Table{Name: "cfg"}}).Row().Scan(&configID)
			if err != nil {
				return nil, errLegacyConsoleScope
			}
			if input.ID == 0 && input.IDs != nil {
				targets, err := legacyCommandTargets(legacyDeviceScope(tx, user).Where("d.id IN (?)", input.IDs))
				if err != nil {
					return nil, err
				}
				ids := legacyCommandIDs(targets)
				if err := tx.Exec("UPDATE devices SET configurationid = ? WHERE id IN (?)", configID, ids).Error; err != nil {
					return nil, err
				}
				return targets, queueAndroidStatusForDevices(tx, ids)
			}
			var duplicate int64
			if err := tx.Table("devices").Where("id <> ? AND (number = ? OR oldnumber = ?)", input.ID, input.Number, input.Number).Count(&duplicate).Error; err != nil {
				return nil, err
			}
			if duplicate != 0 {
				return nil, legacyRejection("error.duplicate.device")
			}
			groups, err := legacySelectedGroups(tx, user, input.Groups)
			if err != nil {
				return nil, err
			}
			values := map[string]any{"number": input.Number, "description": input.Description, "configurationid": configID,
				"imei": input.IMEI, "phone": input.Phone, "custom1": input.Custom1, "custom2": input.Custom2, "custom3": input.Custom3}
			characters := []rune(input.Number)
			if len(characters) > fastSearchChars {
				characters = characters[len(characters)-fastSearchChars:]
			}
			values["fastsearch"] = string(characters)
			id := input.ID
			notify := false
			if id == 0 {
				var limit, count int
				err := tx.Raw(`SELECT CASE WHEN (SELECT count(*) FROM customers) > 1 THEN devicelimit ELSE 0 END, (SELECT count(*) FROM devices WHERE customerid = customers.id) FROM customers WHERE id = ?`, user.CustomerID).Row().Scan(&limit, &count)
				if err != nil {
					return nil, err
				}
				if limit > 0 && count >= limit {
					return nil, legacyRejection("error.device.limit")
				}
				values["customerid"] = user.CustomerID
				values["lastupdate"] = 0
				id, err = insertLegacyRow(tx, "devices", values)
				if err != nil {
					return nil, err
				}
			} else {
				var old struct {
					ConfigurationID int
					Number          string
					OldNumber       *string
				}
				err := legacyDeviceScope(tx, user).Select("d.configurationid AS configuration_id, d.number, d.oldnumber AS old_number").Where("d.id = ?", id).
					Clauses(clause.Locking{Strength: "NO KEY UPDATE", Table: clause.Table{Name: "d"}}).Take(&old).Error
				if err != nil {
					return nil, err
				}
				// Renames retain the prior topic until the existing launcher confirms the new number.
				if input.Number != old.Number {
					values["oldnumber"] = old.Number
					if old.OldNumber != nil {
						values["oldnumber"] = *old.OldNumber
					}
				} else {
					values["oldnumber"] = old.OldNumber
				}
				notify = configID != old.ConfigurationID || input.Number != old.Number
				if err := tx.Table("devices").Where("id = ?", id).Updates(values).Error; err != nil {
					return nil, err
				}
				if err := tx.Exec("DELETE FROM devicegroups WHERE deviceid = ? AND groupid IN (?)",
					id, legacyGroupSearchQuery(tx, user, "").Select("g.id")).Error; err != nil {
					return nil, err
				}
			}
			if err := addLegacyDeviceGroups(tx, []int{id}, groups); err != nil {
				return nil, err
			}
			if err := queueAndroidStatusForDevices(tx, []int{id}); err != nil {
				return nil, err
			}
			if !notify {
				return nil, nil
			}
			return legacyCommandTargets(tx.Table("devices d").Where("d.id = ?", id))
		})
		writeLegacyAction(c, err, "legacy-device-save")
	}
}

func insertLegacyRow(tx *gorm.DB, table string, values map[string]any) (int, error) {
	if err := tx.Table(table).Clauses(legacyReturningID).Create(&values).Error; err != nil {
		return 0, err
	}
	switch id := values["id"].(type) {
	case int:
		return id, nil
	case int32:
		return int(id), nil
	case int64:
		return int(id), nil
	default:
		return 0, errors.New("missing inserted row ID")
	}
}

func legacyCommandIDs(devices []legacyCommandDevice) []int {
	ids := make([]int, 0, len(devices))
	for _, device := range devices {
		ids = append(ids, device.ID)
	}
	return ids
}

func legacySelectedGroups(tx *gorm.DB, user legacyConsoleAccount, groups []legacyNamedItem) ([]int, error) {
	requested := map[int]bool{}
	for _, group := range groups {
		requested[group.ID] = true
	}
	ids := make([]int, 0, len(requested))
	for id := range requested {
		ids = append(ids, id)
	}
	var allowed []int
	err := legacyGroupSearchQuery(tx, user, "").Where("g.id IN (?)", ids).Pluck("g.id", &allowed).Error
	if err == nil && len(allowed) != len(requested) {
		err = errLegacyConsoleScope
	}
	return allowed, err
}

func addLegacyDeviceGroups(tx *gorm.DB, devices, groups []int) error {
	if len(devices) == 0 || len(groups) == 0 {
		return nil
	}
	return tx.Exec(`INSERT INTO devicegroups (deviceid, groupid) SELECT d.id, g.id FROM devices d CROSS JOIN groups g WHERE d.id IN (?) AND g.id IN (?) AND d.customerid = g.customerid AND NOT EXISTS (SELECT 1 FROM devicegroups dg WHERE dg.deviceid = d.id AND dg.groupid = g.id) ON CONFLICT DO NOTHING`, devices, groups).Error
}

func LegacyDeviceGroupBulk(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	var input legacyDeviceChange
	if !decodeLegacyJSON(c, &input) {
		return
	}
	if input.Action != "set" && input.Action != "clear" {
		c.Status(http.StatusBadRequest)
		return
	}
	err := database.Transaction(func(tx *gorm.DB) error {
		if err := lockLegacyCustomer(tx, user.CustomerID); err != nil {
			return err
		}
		groups, err := legacySelectedGroups(tx, user, input.Groups)
		if err != nil {
			return err
		}
		var ids []int
		if err := legacyDeviceScope(tx, user).Where("d.id IN (?)", input.IDs).Pluck("d.id", &ids).Error; err != nil {
			return err
		}
		if input.Action == "set" {
			return addLegacyDeviceGroups(tx, ids, groups)
		}
		return tx.Exec("DELETE FROM devicegroups WHERE deviceid IN (?) AND groupid IN (?)", ids, groups).Error
	})
	writeLegacyAction(c, err, "legacy-device-groups-bulk")
}

func LegacyRemoveDevices(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	var input legacyDeviceChange
	if c.Request.Method == http.MethodDelete {
		id, ok := parseLegacyRouteID(c, "id")
		if !ok {
			return
		}
		input.IDs = []int{id}
	} else if !decodeLegacyJSON(c, &input) {
		return
	}
	err := database.Exec("DELETE FROM devices WHERE id IN (?)",
		legacyDeviceScope(database, user).Select("d.id").Where("d.id IN (?)", input.IDs)).Error
	legacyPublicResult(c, err, "legacy-device-remove")
}
