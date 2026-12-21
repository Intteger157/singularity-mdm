package handlers

import (
	"encoding/json"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type legacyConsolePluginRow struct {
	ID                        int     `json:"id" gorm:"column:id"`
	Identifier                string  `json:"identifier" gorm:"column:identifier"`
	Name                      string  `json:"name" gorm:"column:name"`
	Description               *string `json:"description" gorm:"column:description"`
	CreateTime                *string `json:"createTime" gorm:"column:createtime"`
	Disabled                  bool    `json:"disabled" gorm:"column:disabled"`
	JavascriptModuleFile      *string `json:"javascriptModuleFile" gorm:"column:javascriptmodulefile"`
	FunctionsViewTemplate     *string `json:"functionsViewTemplate" gorm:"column:functionsviewtemplate"`
	SettingsViewTemplate      *string `json:"settingsViewTemplate" gorm:"column:settingsviewtemplate"`
	NameLocalizationKey       string  `json:"nameLocalizationKey" gorm:"column:namelocalizationkey"`
	SettingsPermission        *string `json:"settingsPermission" gorm:"column:settingspermission"`
	FunctionsPermission       *string `json:"functionsPermission" gorm:"column:functionspermission"`
	DeviceFunctionsPermission *string `json:"deviceFunctionsPermission" gorm:"column:devicefunctionspermission"`
	EnabledForDevice          bool    `json:"enabledForDevice" gorm:"column:enabledfordevice"`
}

func LegacyRegisteredPlugins(c *gin.Context) {
	database := legacyRequestDB(c)
	if database == nil {
		legacyPublicResult(c, errLegacyDatabaseUnavailable, "legacy-registered-plugins")
		return
	}
	writeLegacyLookupRows[legacyConsolePluginRow](c, database.Table("plugins").Order("identifier"), "legacy-registered-plugins")
}

func LegacyConsolePlugins(available bool) func(*gin.Context, *gorm.DB, legacyConsoleAccount) {
	return func(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
		query := database.Table("plugins p").Where("NOT p.disabled")
		if available {
			query = query.Where("NOT EXISTS (SELECT 1 FROM pluginsdisabled d WHERE d.pluginid = p.id AND d.customerid = ?)", user.CustomerID)
		}
		writeLegacyLookupRows[legacyConsolePluginRow](c, query.Order("p.identifier"), "legacy-console-plugins")
	}
}

func LegacyDisableConsolePlugins(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	var ids []int
	if !decodeLegacyJSON(c, &ids) {
		return
	}
	err := database.Transaction(func(tx *gorm.DB) error {
		if err := lockLegacyCustomer(tx, user.CustomerID); err != nil {
			return err
		}
		// Record the change while the previous enabled plugin state is still visible.
		if err := auditLegacyConsoleMutation(c, tx, user, "update.plugins", ids); err != nil {
			return err
		}
		if err := tx.Exec("DELETE FROM pluginsdisabled WHERE customerid = ?", user.CustomerID).Error; err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		return tx.Exec("INSERT INTO pluginsdisabled (customerid, pluginid) SELECT ?, id FROM plugins WHERE id IN ?", user.CustomerID, ids).Error
	})
	writeLegacyConsoleMutation(c, err, "legacy-disable-plugins")
}

type legacyMillis int64

func (value *legacyMillis) UnmarshalJSON(data []byte) error {
	if len(data) != 0 && data[0] == '"' {
		var stamp time.Time
		if err := stamp.UnmarshalJSON(data); err != nil {
			return err
		}
		*value = legacyMillis(stamp.UnixMilli())
		return nil
	}
	var stamp int64
	if err := json.Unmarshal(data, &stamp); err != nil {
		return err
	}
	*value = legacyMillis(stamp)
	return nil
}

type legacyTimeFilter struct {
	DateFrom *legacyMillis
	DateTo   *legacyMillis
}

func (filter legacyTimeFilter) apply(query *gorm.DB, column string) *gorm.DB {
	if filter.DateFrom != nil {
		query = query.Where(column+" >= ?", *filter.DateFrom)
	}
	if filter.DateTo != nil {
		query = query.Where(column+" <= ?", *filter.DateTo)
	}
	return query
}

type legacyAuditRecord struct {
	ID         int     `json:"id" gorm:"column:id"`
	CustomerID *int    `json:"customerId" gorm:"column:customerid"`
	UserID     *int    `json:"userId" gorm:"column:userid"`
	CreateTime int64   `json:"createTime" gorm:"column:createtime"`
	Login      *string `json:"login" gorm:"column:login"`
	Action     *string `json:"action" gorm:"column:action"`
	Payload    *string `json:"payload" gorm:"column:payload"`
	IPAddress  *string `json:"ipAddress" gorm:"column:ipaddress"`
	ErrorCode  int     `json:"errorCode" gorm:"column:errorcode"`
}

func LegacyAuditSearch(c *gin.Context, database *gorm.DB, customerID int) {
	filter := struct {
		legacyTimeFilter
		PageNum       int
		PageSize      int
		UserFilter    string
		MessageFilter string
	}{PageNum: 1, PageSize: 50}
	if !decodeLegacyJSON(c, &filter) {
		return
	}
	query := database.Table("plugin_audit_log a").Where("a.customerid = ?", customerID)
	if filter.UserFilter != "" {
		query = query.Joins("JOIN users u ON a.userid = u.id AND u.customerid = a.customerid").Where("u.name = ?", filter.UserFilter)
	}
	if filter.MessageFilter != "" {
		pattern := "%" + filter.MessageFilter + "%"
		query = query.Where("(a.ipaddress ILIKE ? OR a.login ILIKE ? OR a.action ILIKE ?)", pattern, pattern, pattern)
	}
	writeLegacyPage[legacyAuditRecord](c, filter.apply(query, "a.createtime"), "a.createtime DESC, a.id DESC", filter.PageNum, filter.PageSize, "legacy-audit-search")
}
