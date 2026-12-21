package handlers

import (
	"database/sql"
	"errors"
	"net/http"
	"slices"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	launcherLogPackage        = "com.hmdm.launcher"
	launcherLogCollectionRule = "MDM console launcher diagnostics"
	launcherLogSeverity       = "INFO"
)

type launcherLogCollection struct {
	Enabled    bool `json:"enabled"`
	Collecting bool `json:"collecting"`
	Available  bool `json:"available"`
}

func LegacyLauncherLogCollection(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	id, ok := parseLegacyRouteID(c, "id")
	if !ok {
		return
	}
	var device androidSyncDevice
	if err := legacyDeviceScope(database, user).Select("d.id, d.customerid, d.configurationid").
		Where("d.id = ?", id).Take(&device).Error; err != nil {
		legacyPublicResult(c, err, "launcher-log-collection")
		return
	}

	var status launcherLogCollection
	rules := launcherLogCollectionRules(database, user.CustomerID, id)
	err := rules.Where("r.active = true").Select("r.id").Limit(1).Row().Scan(new(int))
	status.Enabled = err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		legacyPublicResult(c, err, "launcher-log-collection")
		return
	}

	_, err = launcherLogAppID(database, user.CustomerID)
	status.Available = err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		legacyPublicResult(c, err, "launcher-log-collection")
		return
	}

	effective, err := loadAndroidLogRules(database, device)
	if err != nil {
		legacyPublicResult(c, err, "launcher-log-collection")
		return
	}
	status.Collecting = slices.ContainsFunc(effective, func(rule androidLogRule) bool {
		return rule.PackageID == launcherLogPackage
	})
	legacyPublicData(c, status)
}

func (commands LegacyAndroidCommands) SetLauncherLogCollection(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	id, ok := parseLegacyRouteID(c, "id")
	if !ok {
		return
	}
	var input struct {
		Enabled *bool `json:"enabled"`
	}
	if !decodeLegacyJSON(c, &input) {
		return
	}
	if input.Enabled == nil {
		c.Status(http.StatusBadRequest)
		return
	}

	err := commands.mutate(database, legacyCommand{MessageType: "configUpdated"}, func(tx *gorm.DB) ([]legacyCommandDevice, error) {
		if err := lockLegacyCustomer(tx, user.CustomerID); err != nil {
			return nil, err
		}
		targets, err := legacyCommandTarget(tx, user, id)
		if err != nil {
			return nil, err
		}

		rules := launcherLogCollectionRules(tx, user.CustomerID, id).Select("r.id")
		if !*input.Enabled {
			result := tx.Exec("DELETE FROM plugin_devicelog_settings_rules WHERE id IN (?)", rules)
			if result.Error != nil || result.RowsAffected == 0 {
				return nil, result.Error
			}
			return targets, nil
		}

		var existing int
		err = rules.Limit(1).Row().Scan(&existing)
		if err == nil {
			return targets, tx.Exec("UPDATE plugin_devicelog_settings_rules SET active = true WHERE id = ?", existing).Error
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		appID, err := launcherLogAppID(tx, user.CustomerID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, legacyRejection("devices.logs.launcherUnavailable")
		}
		if err != nil {
			return nil, err
		}
		if err := ensureLegacyLogSettings(tx, user.CustomerID, 30); err != nil {
			return nil, err
		}
		var settingID int
		if err := tx.Raw("SELECT id FROM plugin_devicelog_settings WHERE customerid = ? ORDER BY id LIMIT 1", user.CustomerID).Row().Scan(&settingID); err != nil {
			return nil, err
		}
		ruleID, err := insertLegacyRow(tx, "plugin_devicelog_settings_rules", map[string]any{
			"settingid": settingID, "name": launcherLogCollectionRule, "applicationid": appID,
			"active": true, "severity": launcherLogSeverity,
		})
		if err != nil {
			return nil, err
		}
		return targets, tx.Exec("INSERT INTO plugin_devicelog_setting_rule_devices (ruleid, deviceid) VALUES (?, ?)", ruleID, id).Error
	})
	writeLegacyAction(c, err, "launcher-log-collection-write")
}

func launcherLogCollectionRules(db *gorm.DB, customerID, deviceID int) *gorm.DB {
	return db.Table("plugin_devicelog_settings_rules r").
		Joins("JOIN plugin_devicelog_settings s ON s.id = r.settingid").
		Joins("JOIN plugin_devicelog_setting_rule_devices rd ON rd.ruleid = r.id").
		Where("s.customerid = ? AND rd.deviceid = ? AND r.name = ?", customerID, deviceID, launcherLogCollectionRule)
}

func launcherLogAppID(db *gorm.DB, customerID int) (int, error) {
	var id int
	err := db.Raw(`SELECT a.id FROM applications a JOIN customers owner ON owner.id = a.customerid
		WHERE a.pkg = ? AND (a.customerid = ? OR owner.master)
		ORDER BY (a.customerid = ?) DESC, a.id LIMIT 1`, launcherLogPackage, customerID, customerID).Row().Scan(&id)
	return id, err
}
