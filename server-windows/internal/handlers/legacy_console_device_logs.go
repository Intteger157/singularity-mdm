package handlers

import (
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type legacyLogSettings struct {
	ID                 *int            `json:"id"`
	CustomerID         int             `json:"customerId" gorm:"column:customerid"`
	LogsPreservePeriod int             `json:"logsPreservePeriod" gorm:"column:logspreserveperiod"`
	Rules              json.RawMessage `json:"rules" gorm:"column:rulesjson"`
}

func LegacyDeviceLogSettings(c *gin.Context, database *gorm.DB, customerID int) {
	var settings legacyLogSettings
	err := database.Transaction(func(tx *gorm.DB) error {
		if err := lockLegacyCustomer(tx, customerID); err != nil {
			return err
		}
		if err := ensureLegacyLogSettings(tx, customerID, 30); err != nil {
			return err
		}
		return tx.Raw(`SELECT s.id, s.customerid, s.logspreserveperiod, COALESCE((
			SELECT jsonb_agg(jsonb_build_object(
				'id', r.id, 'settingId', r.settingid, 'name', r.name, 'active', r.active,
				'applicationId', r.applicationid, 'applicationPkg', a.pkg, 'severity', r.severity, 'filter', r.filter,
				'groupId', g.id, 'groupName', g.name, 'configurationId', cfg.id, 'configurationName', cfg.name,
				'devices', COALESCE((SELECT jsonb_agg(jsonb_build_object('id', d.id, 'name', d.number) ORDER BY d.number)
					FROM plugin_devicelog_setting_rule_devices rd JOIN devices d ON d.id = rd.deviceid
					WHERE rd.ruleid = r.id AND d.customerid = s.customerid), '[]'::jsonb)
			) ORDER BY r.name, r.id)
			FROM plugin_devicelog_settings_rules r
			LEFT JOIN applications a ON a.id = r.applicationid
			LEFT JOIN groups g ON g.id = r.groupid AND g.customerid = s.customerid
			LEFT JOIN configurations cfg ON cfg.id = r.configurationid AND cfg.customerid = s.customerid
			WHERE r.settingid = s.id), '[]'::jsonb) AS rulesjson
			FROM plugin_devicelog_settings s WHERE s.customerid = ? ORDER BY s.id LIMIT 1`, customerID).Scan(&settings).Error
	})
	if err != nil {
		legacyPublicResult(c, err, "legacy-device-log-settings")
		return
	}
	legacyPublicData(c, settings)
}

func lockLegacyCustomer(tx *gorm.DB, customerID int) error {
	var id int
	return tx.Raw("SELECT id FROM customers WHERE id = ? FOR NO KEY UPDATE", customerID).Row().Scan(&id)
}

func ensureLegacyLogSettings(tx *gorm.DB, customerID, period int) error {
	return tx.Exec(`INSERT INTO plugin_devicelog_settings (customerid, logspreserveperiod)
		SELECT ?, ? WHERE NOT EXISTS (SELECT 1 FROM plugin_devicelog_settings WHERE customerid = ?)`,
		customerID, period, customerID).Error
}

func LegacySaveDeviceLogSettings(c *gin.Context, database *gorm.DB, customerID int) {
	settings := legacyLogSettings{LogsPreservePeriod: 30}
	if !decodeLegacyJSON(c, &settings) {
		return
	}
	err := database.Transaction(func(tx *gorm.DB) error {
		if err := lockLegacyCustomer(tx, customerID); err != nil {
			return err
		}
		if settings.ID == nil {
			return ensureLegacyLogSettings(tx, customerID, settings.LogsPreservePeriod)
		}
		return tx.Exec("UPDATE plugin_devicelog_settings SET logspreserveperiod = ? WHERE id = ? AND customerid = ?",
			settings.LogsPreservePeriod, *settings.ID, customerID).Error
	})
	legacyPublicResult(c, err, "legacy-save-device-log-settings")
}

type legacyDeviceLogRow struct {
	ID             int     `json:"id" gorm:"column:id"`
	CustomerID     int     `json:"customerId" gorm:"column:customerid"`
	DeviceID       int     `json:"deviceId" gorm:"column:deviceid"`
	DeviceNumber   string  `json:"deviceNumber" gorm:"column:devicenumber"`
	ApplicationID  int     `json:"applicationId" gorm:"column:applicationid"`
	ApplicationPkg string  `json:"applicationPkg" gorm:"column:applicationpkg"`
	CreateTime     int64   `json:"createTime" gorm:"column:createtime"`
	IPAddress      *string `json:"ipAddress" gorm:"column:ipaddress"`
	Severity       string  `json:"severity" gorm:"column:severity"`
	SeverityOrder  int     `json:"severityOrder" gorm:"column:severityorder"`
	Message        string  `json:"message" gorm:"column:message"`
}

func LegacyDeviceLogSearch(export bool) func(*gin.Context, *gorm.DB, legacyConsoleAccount) {
	return func(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
		filter := struct {
			legacyMessageFilter
			DeviceID          int
			ApplicationFilter string
			Severity          *int
		}{legacyMessageFilter: legacyMessageFilter{PageNum: 1, PageSize: 50}}
		if !decodeLegacyJSON(c, &filter) {
			return
		}
		query := database.Table("plugin_devicelog_log logs").
			Select("logs.*, d.number AS devicenumber, a.pkg AS applicationpkg").
			Joins("JOIN devices d ON d.id = logs.deviceid AND d.customerid = logs.customerid").
			Joins("JOIN users u ON u.id = ? AND u.customerid = d.customerid", user.ID).
			Joins("LEFT JOIN applications a ON a.id = logs.applicationid").
			Where("logs.customerid = ? AND "+legacyDeviceAccess, user.CustomerID)
		if filter.DeviceID != 0 {
			query = query.Where("d.id = ?", filter.DeviceID)
			filter.DeviceFilter = ""
		}
		for column, value := range map[string]string{"d.number": filter.DeviceFilter, "a.pkg": filter.ApplicationFilter, "logs.message": filter.MessageFilter} {
			if value = strings.TrimSpace(value); value != "" {
				query = query.Where(column+" ILIKE ?", "%"+value+"%")
			}
		}
		if filter.Severity != nil && *filter.Severity != -1 {
			query = query.Where("logs.severityorder <= ?", *filter.Severity)
		}
		query = filter.apply(query, "logs.createtime")
		order := "logs.createtime DESC, logs.id DESC"
		if export || filter.Export {
			order = "logs.createtime ASC, logs.id ASC"
		}
		if filter.SortValue == "deviceNumber" {
			order = "d.number ASC, " + order
		}
		if !export {
			writeLegacyPage[legacyDeviceLogRow](c, query, order, filter.PageNum, filter.PageSize, "legacy-device-log-search")
			return
		}
		rows, err := query.Order(order).Rows()
		if err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		defer rows.Close()
		c.Header("Content-Type", "text/plain")
		c.Header("Content-Disposition", `attachment; filename="logs.csv"`)
		c.Header("Cache-Control", "no-cache")
		streamLegacyCSV(c, rows, func(row *legacyDeviceLogRow) []string {
			return []string{row.DeviceNumber, time.UnixMilli(row.CreateTime).Format("02/01/2006 15:04:05.000"),
				row.ApplicationPkg, row.Severity, row.Message}
		}, database, nil)
	}
}

func streamLegacyCSV[T any](c *gin.Context, rows *sql.Rows, values func(*T) []string, database *gorm.DB, header []string) {
	writer := csv.NewWriter(c.Writer)
	if header != nil {
		if err := writer.Write(header); err != nil {
			return
		}
	}
	for rows.Next() {
		var row T
		if err := database.ScanRows(rows, &row); err != nil {
			log.Printf("[legacy-csv] scan failed (%T)", err)
			break
		}
		if err := writer.Write(values(&row)); err != nil {
			break
		}
	}
	writer.Flush()
	if err := errors.Join(rows.Err(), writer.Error()); err != nil {
		log.Printf("[legacy-csv] export failed (%T)", err)
	}
	c.Status(http.StatusOK)
}
