package handlers

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type legacyLogRule struct {
	ID              int
	Name            string
	Active          bool
	ApplicationID   int
	Severity        string
	Filter          *string
	GroupID         *int
	ConfigurationID *int
	Devices         []legacyNamedItem
}

func (commands LegacyAndroidCommands) SaveLogRule(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	input := legacyLogRule{Active: true}
	if !decodeLegacyJSON(c, &input) {
		return
	}
	if strings.TrimSpace(input.Name) == "" || input.Name == launcherLogCollectionRule || input.ApplicationID <= 0 || input.Severity == "" {
		androidSyncResponse(c, "error.internal.server")
		return
	}
	err := commands.mutate(database, legacyCommand{MessageType: "configUpdated"}, func(tx *gorm.DB) ([]legacyCommandDevice, error) {
		if err := lockLegacyCustomer(tx, user.CustomerID); err != nil {
			return nil, err
		}
		if err := requireLegacyConfigApp(tx, user.CustomerID, input.ApplicationID); err != nil {
			return nil, err
		}
		if input.ConfigurationID != nil {
			if err := lockLegacyConfiguration(tx, user, *input.ConfigurationID); err != nil {
				return nil, err
			}
		}
		if input.GroupID != nil {
			if _, err := legacySelectedGroups(tx, user, []legacyNamedItem{{ID: *input.GroupID}}); err != nil {
				return nil, err
			}
		}
		var targets []legacyCommandDevice
		if input.ID != 0 {
			var err error
			targets, err = legacyExistingRuleTargets(tx, user, input.ID)
			if err != nil {
				return nil, err
			}
		}
		var settingID int
		if err := ensureLegacyLogSettings(tx, user.CustomerID, 30); err != nil {
			return nil, err
		}
		if err := tx.Raw("SELECT id FROM plugin_devicelog_settings WHERE customerid = ? ORDER BY id LIMIT 1", user.CustomerID).Row().Scan(&settingID); err != nil {
			return nil, err
		}
		values := map[string]any{"name": input.Name, "active": input.Active, "applicationid": input.ApplicationID, "severity": input.Severity,
			"filter": input.Filter, "groupid": input.GroupID, "configurationid": input.ConfigurationID}
		if input.ID == 0 {
			values["settingid"] = settingID
			id, err := insertLegacyRow(tx, "plugin_devicelog_settings_rules", values)
			if err != nil {
				return nil, err
			}
			input.ID = id
		} else {
			if err := tx.Table("plugin_devicelog_settings_rules").Where("id = ? AND settingid IN (SELECT id FROM plugin_devicelog_settings WHERE customerid = ?)", input.ID, user.CustomerID).
				Updates(values).Error; err != nil {
				return nil, err
			}
			if err := tx.Exec("DELETE FROM plugin_devicelog_setting_rule_devices WHERE ruleid = ?", input.ID).Error; err != nil {
				return nil, err
			}
		}
		idsSet := map[int]bool{}
		for _, device := range input.Devices {
			idsSet[device.ID] = true
		}
		ids := make([]int, 0, len(idsSet))
		for id := range idsSet {
			ids = append(ids, id)
		}
		if len(ids) != 0 {
			result := tx.Exec("INSERT INTO plugin_devicelog_setting_rule_devices (ruleid, deviceid) SELECT ?, allowed.id FROM (?) allowed",
				input.ID, legacyDeviceScope(tx, user).Select("d.id").Where("d.id IN (?)", ids))
			if result.Error != nil {
				return nil, result.Error
			}
			if result.RowsAffected != int64(len(ids)) {
				return nil, errLegacyConsoleScope
			}
		}
		updated, err := legacyExistingRuleTargets(tx, user, input.ID)
		if err != nil {
			return nil, err
		}
		seen := map[int]bool{}
		for _, target := range targets {
			seen[target.ID] = true
		}
		for _, target := range updated {
			if !seen[target.ID] {
				targets = append(targets, target)
			}
		}
		return targets, nil
	})
	writeLegacyAction(c, err, "legacy-log-rule-write")
}

func legacyExistingRuleTargets(tx *gorm.DB, user legacyConsoleAccount, id int) ([]legacyCommandDevice, error) {
	var file struct {
		ID              int
		GroupID         *int
		ConfigurationID *int
	}
	err := tx.Table("plugin_devicelog_settings_rules r").Select("r.id, r.groupid AS group_id, r.configurationid AS configuration_id").
		Joins("JOIN plugin_devicelog_settings s ON s.id = r.settingid").Where("r.id = ? AND s.customerid = ? AND r.name <> ?", id, user.CustomerID, launcherLogCollectionRule).Take(&file).Error
	if err != nil {
		return nil, err
	}
	var ids []int
	if err := tx.Table("plugin_devicelog_setting_rule_devices").Where("ruleid = ?", id).Pluck("deviceid", &ids).Error; err != nil {
		return nil, err
	}
	query := legacyDeviceScope(tx, user)
	if len(ids) != 0 {
		query = query.Where("d.id IN (?)", ids)
	} else {
		if file.GroupID != nil {
			query = query.Where("EXISTS (SELECT 1 FROM devicegroups dg WHERE dg.deviceid = d.id AND dg.groupid = ?)", *file.GroupID)
		}
		if file.ConfigurationID != nil {
			query = query.Where("d.configurationid = ?", *file.ConfigurationID)
		}
	}
	return legacyCommandTargets(query)
}

func (commands LegacyAndroidCommands) DeleteLogRule(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	id, ok := parseLegacyRouteID(c, "id")
	if !ok {
		return
	}
	err := commands.mutate(database, legacyCommand{MessageType: "configUpdated"}, func(tx *gorm.DB) ([]legacyCommandDevice, error) {
		if err := lockLegacyCustomer(tx, user.CustomerID); err != nil {
			return nil, err
		}
		targets, err := legacyExistingRuleTargets(tx, user, id)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return targets, tx.Exec("DELETE FROM plugin_devicelog_settings_rules WHERE id = ? AND settingid IN (SELECT id FROM plugin_devicelog_settings WHERE customerid = ?)",
			id, user.CustomerID).Error
	})
	writeLegacyAction(c, err, "legacy-log-rule-delete")
}
