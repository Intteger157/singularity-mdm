package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"slices"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type legacyConsoleSettings struct {
	ID                       *int    `json:"id" gorm:"column:id"`
	BackgroundColor          *string `json:"backgroundColor" gorm:"column:backgroundcolor"`
	TextColor                *string `json:"textColor" gorm:"column:textcolor"`
	BackgroundImageURL       *string `json:"backgroundImageUrl" gorm:"column:backgroundimageurl"`
	IconSize                 string  `json:"iconSize" gorm:"column:iconsize"`
	DesktopHeader            string  `json:"desktopHeader" gorm:"column:desktopheader"`
	DesktopHeaderTemplate    *string `json:"desktopHeaderTemplate" gorm:"column:desktopheadertemplate"`
	CustomerID               int     `json:"customerId" gorm:"column:customerid"`
	UseDefaultLanguage       bool    `json:"useDefaultLanguage" gorm:"column:usedefaultlanguage"`
	Language                 *string `json:"language" gorm:"column:language"`
	CreateNewDevices         bool    `json:"createNewDevices" gorm:"column:createnewdevices"`
	NewDeviceGroupID         *int    `json:"newDeviceGroupId" gorm:"column:newdevicegroupid"`
	NewDeviceConfigurationID *int    `json:"newDeviceConfigurationId" gorm:"column:newdeviceconfigurationid"`
	PhoneNumberFormat        *string `json:"phoneNumberFormat" gorm:"column:phonenumberformat"`
	CustomPropertyName1      *string `json:"customPropertyName1" gorm:"column:custompropertyname1"`
	CustomPropertyName2      *string `json:"customPropertyName2" gorm:"column:custompropertyname2"`
	CustomPropertyName3      *string `json:"customPropertyName3" gorm:"column:custompropertyname3"`
	CustomMultiline1         bool    `json:"customMultiline1" gorm:"column:custommultiline1"`
	CustomMultiline2         bool    `json:"customMultiline2" gorm:"column:custommultiline2"`
	CustomMultiline3         bool    `json:"customMultiline3" gorm:"column:custommultiline3"`
	CustomSend1              bool    `json:"customSend1" gorm:"column:customsend1"`
	CustomSend2              bool    `json:"customSend2" gorm:"column:customsend2"`
	CustomSend3              bool    `json:"customSend3" gorm:"column:customsend3"`
	SendDescription          bool    `json:"sendDescription" gorm:"column:senddescription"`
	PasswordReset            bool    `json:"passwordReset" gorm:"column:passwordreset"`
	PasswordLength           int     `json:"passwordLength" gorm:"column:passwordlength"`
	PasswordStrength         int     `json:"passwordStrength" gorm:"column:passwordstrength"`
	TwoFactor                bool    `json:"twoFactor" gorm:"column:twofactor"`
	IdleLogout               *int    `json:"idleLogout" gorm:"column:idlelogout"`
	SingleCustomer           bool    `json:"singleCustomer" gorm:"column:singlecustomer"`
	AccountType              int     `json:"accountType" gorm:"column:accounttype"`
	ExpiryTime               *int64  `json:"expiryTime" gorm:"column:expirytime"`
	DeviceLimit              int     `json:"deviceLimit" gorm:"column:devicelimit"`
	DeviceCount              int     `json:"deviceCount" gorm:"column:devicecount"`
	SizeLimit                int     `json:"sizeLimit" gorm:"column:sizelimit"`
}

func defaultLegacyConsoleSettings() legacyConsoleSettings {
	return legacyConsoleSettings{IconSize: "SMALL", DesktopHeader: "NO_HEADER", UseDefaultLanguage: true}
}

func LegacyConsoleSettings(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	settings := defaultLegacyConsoleSettings()
	if err := database.Table("settings").Where("customerid = ?", user.CustomerID).Limit(1).Find(&settings).Error; err != nil {
		legacyPublicResult(c, err, "legacy-settings")
		return
	}
	err := database.Raw("SELECT NOT EXISTS (SELECT 1 FROM customers WHERE id > 1)").Scan(&settings.SingleCustomer).Error
	if err != nil {
		legacyPublicResult(c, err, "legacy-settings")
		return
	}
	if !settings.SingleCustomer {
		var limits struct {
			AccountType int    `gorm:"column:accounttype"`
			ExpiryTime  *int64 `gorm:"column:expirytime"`
			DeviceLimit int    `gorm:"column:devicelimit"`
			SizeLimit   int    `gorm:"column:sizelimit"`
			DeviceCount int    `gorm:"column:devicecount"`
		}
		err = database.Raw(`SELECT CASE WHEN master THEN 3 ELSE accounttype END AS accounttype,
			CASE WHEN NOT master THEN expirytime END AS expirytime,
			CASE WHEN NOT master THEN devicelimit ELSE 0 END AS devicelimit,
			CASE WHEN NOT master THEN sizelimit ELSE 0 END AS sizelimit,
			(SELECT COUNT(*) FROM devices WHERE customerid = customers.id) AS devicecount
			FROM customers WHERE id = ?`, user.CustomerID).Scan(&limits).Error
		settings.AccountType = limits.AccountType
		settings.ExpiryTime = limits.ExpiryTime
		settings.DeviceLimit = limits.DeviceLimit
		settings.SizeLimit = limits.SizeLimit
		settings.DeviceCount = limits.DeviceCount
	}
	if err != nil {
		legacyPublicResult(c, err, "legacy-settings")
		return
	}
	legacyPublicData(c, settings)
}

func LegacySaveDesignSettings(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	settings := defaultLegacyConsoleSettings()
	if !decodeLegacyJSON(c, &settings) {
		return
	}
	switch settings.IconSize {
	case "SMALL", "MEDIUM", "LARGE":
	default:
		androidSyncResponse(c, "error.internal.server")
		return
	}
	switch settings.DesktopHeader {
	case "NO_HEADER", "DEVICE_ID", "DESCRIPTION", "CUSTOM1", "CUSTOM2", "CUSTOM3", "TEMPLATE":
	default:
		androidSyncResponse(c, "error.internal.server")
		return
	}
	saveLegacySettings(c, database, user, "update.design", map[string]any{
		"backgroundcolor":       settings.BackgroundColor,
		"textcolor":             settings.TextColor,
		"backgroundimageurl":    settings.BackgroundImageURL,
		"iconsize":              settings.IconSize,
		"desktopheader":         settings.DesktopHeader,
		"desktopheadertemplate": settings.DesktopHeaderTemplate,
	})
}

func LegacySaveLanguageSettings(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	settings := defaultLegacyConsoleSettings()
	if !decodeLegacyJSON(c, &settings) {
		return
	}
	saveLegacySettings(c, database, user, "update.language", map[string]any{
		"usedefaultlanguage": settings.UseDefaultLanguage,
		"language":           settings.Language,
	})
}

func LegacySaveMiscSettings(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	var settings legacyConsoleSettings
	if !decodeLegacyJSON(c, &settings) {
		return
	}
	saveLegacySettings(c, database, user, "", map[string]any{
		"createnewdevices":         settings.CreateNewDevices,
		"newdevicegroupid":         settings.NewDeviceGroupID,
		"newdeviceconfigurationid": settings.NewDeviceConfigurationID,
		"phonenumberformat":        settings.PhoneNumberFormat,
		"custompropertyname1":      settings.CustomPropertyName1,
		"custompropertyname2":      settings.CustomPropertyName2,
		"custompropertyname3":      settings.CustomPropertyName3,
		"custommultiline1":         settings.CustomMultiline1,
		"custommultiline2":         settings.CustomMultiline2,
		"custommultiline3":         settings.CustomMultiline3,
		"customsend1":              settings.CustomSend1,
		"customsend2":              settings.CustomSend2,
		"customsend3":              settings.CustomSend3,
		"senddescription":          settings.SendDescription,
		"passwordreset":            settings.PasswordReset,
		"passwordlength":           settings.PasswordLength,
		"passwordstrength":         settings.PasswordStrength,
		"idlelogout":               settings.IdleLogout,
	})
}

func LegacySaveAndroidEnrollmentDefaults(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	var request struct {
		CreateNewDevices         *bool
		NewDeviceGroupID         *int
		NewDeviceConfigurationID *int
		Language                 *string
	}
	if !decodeLegacyJSON(c, &request) {
		return
	}
	if request.CreateNewDevices == nil || request.Language == nil {
		androidSyncResponse(c, "error.params.missing")
		return
	}
	var language *string
	switch *request.Language {
	case "en_US", "ru_RU":
		language = request.Language
	case "":
	default:
		androidSyncResponse(c, "error.params.missing")
		return
	}
	saveLegacySettings(c, database, user, "update.android.enrollment", map[string]any{
		"createnewdevices":         *request.CreateNewDevices,
		"newdevicegroupid":         request.NewDeviceGroupID,
		"newdeviceconfigurationid": request.NewDeviceConfigurationID,
		"usedefaultlanguage":       language == nil,
		"language":                 language,
	})
}

func LegacySaveConsoleSecurity(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	var request struct{ PasswordReset *bool }
	if !decodeLegacyJSON(c, &request) {
		return
	}
	if request.PasswordReset == nil {
		androidSyncResponse(c, "error.params.missing")
		return
	}
	saveLegacySettings(c, database, user, "update.console.security", map[string]any{
		"passwordreset": *request.PasswordReset,
	})
}

func saveLegacySettings(c *gin.Context, database *gorm.DB, user legacyConsoleAccount, action string, fields map[string]any) {
	err := database.Transaction(func(tx *gorm.DB) error {
		for table, column := range map[string]string{"groups": "newdevicegroupid", "configurations": "newdeviceconfigurationid"} {
			if id, ok := fields[column].(*int); ok && id != nil {
				var exists bool
				err := tx.Raw("SELECT EXISTS (SELECT 1 FROM "+table+" WHERE id = ? AND customerid = ?)", *id, user.CustomerID).Scan(&exists).Error
				if err != nil {
					return err
				}
				if !exists {
					return errLegacyConsoleScope
				}
			}
		}
		fields["customerid"] = user.CustomerID
		if err := legacyConsoleUpsert(tx, "settings", fields, "customerid"); err != nil {
			return err
		}
		return auditLegacyConsoleMutation(c, tx, user, action, fields)
	})
	writeLegacyConsoleMutation(c, err, "legacy-save-settings")
}

func LegacySaveRoleSettings(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	var settings []legacyConsoleRoleSettings
	if !decodeLegacyJSON(c, &settings) {
		return
	}
	err := database.Transaction(func(tx *gorm.DB) error {
		for _, row := range settings {
			var exists bool
			if err := tx.Raw("SELECT EXISTS (SELECT 1 FROM userroles WHERE id = ? AND (NOT superadmin OR ?))",
				row.RoleID, user.SuperAdmin).Scan(&exists).Error; err != nil {
				return err
			}
			if !exists {
				return errLegacyConsoleScope
			}
			fields := map[string]any{
				"customerid": user.CustomerID, "roleid": row.RoleID,
				"columndisplayeddevicestatus":            row.ColumnDisplayedDeviceStatus,
				"columndisplayeddevicedate":              row.ColumnDisplayedDeviceDate,
				"columndisplayeddevicenumber":            row.ColumnDisplayedDeviceNumber,
				"columndisplayeddevicemodel":             row.ColumnDisplayedDeviceModel,
				"columndisplayeddevicepermissionsstatus": row.ColumnDisplayedDevicePermissionsStatus,
				"columndisplayeddeviceappinstallstatus":  row.ColumnDisplayedDeviceAppInstallStatus,
				"columndisplayeddevicefilesstatus":       row.ColumnDisplayedDeviceFilesStatus,
				"columndisplayeddeviceconfiguration":     row.ColumnDisplayedDeviceConfiguration,
				"columndisplayeddeviceimei":              row.ColumnDisplayedDeviceImei,
				"columndisplayeddevicephone":             row.ColumnDisplayedDevicePhone,
				"columndisplayeddevicedesc":              row.ColumnDisplayedDeviceDesc,
				"columndisplayeddevicegroup":             row.ColumnDisplayedDeviceGroup,
				"columndisplayedlauncherversion":         row.ColumnDisplayedLauncherVersion,
				"columndisplayedbatterylevel":            row.ColumnDisplayedBatteryLevel,
				"columndisplayeddefaultlauncher":         row.ColumnDisplayedDefaultLauncher,
				"columndisplayedmdmmode":                 row.ColumnDisplayedMdmMode,
				"columndisplayedkioskmode":               row.ColumnDisplayedKioskMode,
				"columndisplayedandroidversion":          row.ColumnDisplayedAndroidVersion,
				"columndisplayedenrollmentdate":          row.ColumnDisplayedEnrollmentDate,
				"columndisplayedserial":                  row.ColumnDisplayedSerial,
				"columndisplayedpublicip":                row.ColumnDisplayedPublicIp,
				"columndisplayedcustom1":                 row.ColumnDisplayedCustom1,
				"columndisplayedcustom2":                 row.ColumnDisplayedCustom2,
				"columndisplayedcustom3":                 row.ColumnDisplayedCustom3,
			}
			if err := legacyConsoleUpsert(tx, "userrolesettings", fields, "customerid", "roleid"); err != nil {
				return err
			}
		}
		return auditLegacyConsoleMutation(c, tx, user, "update.user.roles", settings)
	})
	writeLegacyConsoleMutation(c, err, "legacy-save-role-settings")
}

func legacyConsoleUpsert(database *gorm.DB, table string, values map[string]any, keys ...string) error {
	columns := make([]clause.Column, 0, len(keys))
	for _, key := range keys {
		columns = append(columns, clause.Column{Name: key})
	}
	updates := make([]string, 0, len(values)-len(keys))
	for column := range values {
		if !slices.Contains(keys, column) {
			updates = append(updates, column)
		}
	}
	slices.Sort(updates)
	return database.Table(table).Clauses(clause.OnConflict{
		Columns: columns, DoUpdates: clause.AssignmentColumns(updates),
	}).Create(values).Error
}

var errLegacyConsoleScope = errors.New("legacy console resource outside scope")

func writeLegacyConsoleMutation(c *gin.Context, err error, route string) {
	if errors.Is(err, errLegacyConsoleScope) {
		androidSyncResponse(c, "error.permission.denied")
		return
	}
	legacyPublicResult(c, err, route)
}

// LegacyAuditIP records the address resolved by the legacy trusted-proxy middleware.
func LegacyAuditIP(resolve func(*http.Request) netip.Addr) gin.HandlerFunc {
	return func(c *gin.Context) {
		if addr := resolve(c.Request); addr.IsValid() {
			c.Set("legacyAuditIP", addr.String())
		}
		c.Next()
	}
}

func auditLegacyConsoleMutation(c *gin.Context, tx *gorm.DB, user legacyConsoleAccount, action string, fields any) error {
	if action == "" {
		return nil
	}
	err := requireAndroidPlugin(tx, user.CustomerID, "audit")
	if errors.Is(err, errAndroidPluginDisabled) {
		return nil
	}
	if err != nil {
		return err
	}
	body, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	payload := fmt.Sprintf("Method: %s\nURI: %s\nBody: %s\nUser-Agent: %s",
		c.Request.Method, c.Request.URL.EscapedPath(), body, c.Request.UserAgent())
	return tx.Exec(`INSERT INTO plugin_audit_log (customerid, userid, login, action, payload, ipaddress)
		SELECT customerid, id, login, ?, ?, ? FROM users WHERE id = ?`,
		"plugin.audit.action."+action, payload, c.GetString("legacyAuditIP"), user.ID).Error
}
