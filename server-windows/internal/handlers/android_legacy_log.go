package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"slices"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var androidLogLevels = [...]string{"NONE", "ERROR", "WARNING", "INFO", "DEBUG", "VERBOSE"}

type androidUploadedLog struct {
	Timestamp *int64  `json:"timestamp"`
	PackageID *string `json:"packageId"`
	LogLevel  int     `json:"logLevel"`
	Message   *string `json:"message"`
}

type androidLogRow struct {
	CreateTime    *int64 `gorm:"column:createtime"`
	CustomerID    int    `gorm:"column:customerid"`
	DeviceID      int    `gorm:"column:deviceid"`
	ApplicationID int    `gorm:"column:applicationid"`
	IPAddress     string `gorm:"column:ipaddress"`
	Severity      string
	SeverityOrder int `gorm:"column:severityorder"`
	Message       *string
}

func AndroidLegacyUploadLogs(resolveIP func(*http.Request) netip.Addr) gin.HandlerFunc {
	return func(c *gin.Context) {
		var input []*androidUploadedLog
		if err := json.NewDecoder(c.Request.Body).Decode(&input); err != nil {
			c.Status(http.StatusBadRequest)
			return
		}
		database, device, err := androidPluginDevice(c, "devicelog")
		if err != nil {
			legacyPublicResult(c, err, "android-device-log")
			return
		}
		legacyPublicResult(c, storeAndroidLogs(database, device, input, resolveIP(c.Request)), "android-device-log")
	}
}

func storeAndroidLogs(database *gorm.DB, device androidSyncDevice, input []*androidUploadedLog, address netip.Addr) error {
	if input == nil {
		return errors.New("missing device log list")
	}
	packages := make(map[string]struct{})
	for _, record := range input {
		if record != nil && record.PackageID != nil {
			packages[*record.PackageID] = struct{}{}
		}
	}
	appIDs := make(map[string]int)
	if len(packages) > 0 {
		names := make([]string, 0, len(packages))
		for name := range packages {
			names = append(names, name)
		}
		var apps []struct {
			ID  int
			Pkg string
		}
		if err := database.Raw(`SELECT a.id, a.pkg FROM applications a JOIN customers c ON c.id = a.customerid
			WHERE (a.customerid = ? OR c.master IS TRUE) AND a.pkg IN ?
			ORDER BY (a.customerid = ?) DESC, a.id`, device.CustomerID, names, device.CustomerID).Scan(&apps).Error; err != nil {
			return err
		}
		for _, app := range apps {
			if _, exists := appIDs[app.Pkg]; !exists {
				appIDs[app.Pkg] = app.ID
			}
		}
	}

	var ip string
	if address.IsValid() {
		ip = address.String()
	}
	rows := make([]androidLogRow, 0, len(input))
	for _, record := range input {
		if record == nil || record.PackageID == nil {
			continue
		}
		appID, exists := appIDs[*record.PackageID]
		if !exists {
			// The shared log table requires a registered application ID.
			continue
		}
		row := androidLogRow{
			CreateTime: record.Timestamp, CustomerID: device.CustomerID, DeviceID: device.ID,
			ApplicationID: appID, IPAddress: ip, Message: record.Message,
		}
		if record.LogLevel >= 0 && record.LogLevel < len(androidLogLevels) {
			row.SeverityOrder = record.LogLevel
		}
		row.Severity = androidLogLevels[row.SeverityOrder]
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil
	}
	return database.Table("plugin_devicelog_log").CreateInBatches(&rows, 500).Error
}

type androidLogRule struct {
	PackageID string `json:"packageId,omitempty"`
	LogLevel  int    `json:"logLevel"`
	Filter    string `json:"filter,omitempty"`
}

func AndroidLegacyLogRules(c *gin.Context) {
	database, device, err := androidPluginDevice(c, "devicelog")
	if err != nil {
		legacyPublicResult(c, err, "android-log-rules")
		return
	}
	rules, err := loadAndroidLogRules(database, device)
	if err != nil {
		legacyPublicResult(c, err, "android-log-rules")
		return
	}
	legacyPublicData(c, rules)
}

func loadAndroidLogRules(database *gorm.DB, device androidSyncDevice) ([]androidLogRule, error) {
	var rules []struct {
		PackageID                                             string `gorm:"column:package_id"`
		Severity                                              string
		Filter                                                string
		ConsoleRule                                           bool
		DefaultRule, ConfigurationRule, GroupRule, DeviceRule bool
	}
	err := database.Raw(`SELECT COALESCE(a.pkg, '') AS package_id, r.severity, COALESCE(r.filter, '') AS filter,
		r.name = ? AS console_rule,
		r.configurationid IS NULL AND r.groupid IS NULL AND NOT EXISTS (
			SELECT 1 FROM plugin_devicelog_setting_rule_devices rd JOIN devices d ON d.id = rd.deviceid
			WHERE rd.ruleid = r.id) AS default_rule,
		COALESCE(r.configurationid = NULLIF(?, 0), false) AS configuration_rule,
		EXISTS (SELECT 1 FROM devicegroups dg WHERE dg.deviceid = ? AND dg.groupid = r.groupid) AS group_rule,
		EXISTS (SELECT 1 FROM plugin_devicelog_setting_rule_devices rd
			WHERE rd.ruleid = r.id AND rd.deviceid = ?) AS device_rule
		FROM plugin_devicelog_settings s JOIN plugin_devicelog_settings_rules r ON r.settingid = s.id
		LEFT JOIN applications a ON a.id = r.applicationid
		WHERE s.customerid = ? AND r.active = true AND r.severity <> 'NONE'
		ORDER BY r.name, r.id`, launcherLogCollectionRule, device.ConfigurationID, device.ID, device.ID, device.CustomerID).Scan(&rules).Error
	if err != nil {
		return nil, err
	}

	var scoped [4][]androidLogRule
	var consoleRules []androidLogRule
	for _, rule := range rules {
		level := slices.Index(androidLogLevels[:], rule.Severity)
		if level < 1 {
			continue
		}
		resolved := androidLogRule{PackageID: rule.PackageID, LogLevel: level, Filter: rule.Filter}
		if rule.ConsoleRule {
			// A deleted device leaves no rule assignment. Never turn its collection into a default rule.
			if rule.DeviceRule {
				consoleRules = append(consoleRules, resolved)
			}
			continue
		}
		for i, matches := range [...]bool{rule.DefaultRule, rule.ConfigurationRule, rule.GroupRule, rule.DeviceRule} {
			if matches {
				scoped[i] = append(scoped[i], resolved)
			}
		}
	}
	result := make([]androidLogRule, 0)
	for _, preferred := range scoped {
		result = slices.DeleteFunc(result, func(rule androidLogRule) bool {
			return slices.ContainsFunc(preferred, func(candidate androidLogRule) bool {
				return rule.PackageID == candidate.PackageID
			})
		})
		result = append(result, preferred...)
	}
	return append(result, consoleRules...), nil
}
