package handlers

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// LegacyConsoleLookup checks the Java bearer token and any required role permission.
func LegacyConsoleLookup(jwtSecret, permission string) func(func(*gin.Context, *gorm.DB, legacyConsoleAccount)) gin.HandlerFunc {
	return func(handler func(*gin.Context, *gorm.DB, legacyConsoleAccount)) gin.HandlerFunc {
		return func(c *gin.Context) {
			database, user, ok := authenticateLegacyConsole(c, jwtSecret, permission)
			if !ok {
				return
			}
			if !user.Allowed {
				androidSyncResponse(c, "error.permission.denied")
				return
			}
			c.Header("Cache-Control", "no-store")
			handler(c, database, user)
		}
	}
}

// Configurations in the search response use console enum values and JSON names.
type legacyConfigurationSearchRow struct {
	ID                         int               `json:"id"`
	Name                       string            `json:"name"`
	Description                *string           `json:"description"`
	Password                   *string           `json:"password"`
	Type                       int               `json:"type"`
	Applications               []json.RawMessage `json:"applications" gorm:"-"`
	CustomerID                 int               `json:"customerId" gorm:"column:customerid"`
	AutoUpdate                 bool              `json:"autoUpdate" gorm:"-"`
	BlockStatusBar             bool              `json:"blockStatusBar" gorm:"column:blockstatusbar"`
	SystemUpdateType           int               `json:"systemUpdateType" gorm:"column:systemupdatetype"`
	SystemUpdateFrom           *string           `json:"systemUpdateFrom" gorm:"column:systemupdatefrom"`
	SystemUpdateTo             *string           `json:"systemUpdateTo" gorm:"column:systemupdateto"`
	ScheduleAppUpdate          bool              `json:"scheduleAppUpdate" gorm:"column:scheduleappupdate"`
	AppUpdateFrom              *string           `json:"appUpdateFrom" gorm:"column:appupdatefrom"`
	AppUpdateTo                *string           `json:"appUpdateTo" gorm:"column:appupdateto"`
	DownloadUpdates            string            `json:"downloadUpdates" gorm:"column:downloadupdates"`
	GPS                        *bool             `json:"gps"`
	Bluetooth                  *bool             `json:"bluetooth"`
	Wifi                       *bool             `json:"wifi"`
	MobileData                 *bool             `json:"mobileData" gorm:"column:mobiledata"`
	USBStorage                 *bool             `json:"usbStorage" gorm:"column:usbstorage"`
	RequestUpdates             string            `json:"requestUpdates" gorm:"column:requestupdates"`
	DisableLocation            *bool             `json:"disableLocation" gorm:"column:disablelocation"`
	AppPermissions             string            `json:"appPermissions" gorm:"column:apppermissions"`
	PushOptions                *string           `json:"pushOptions" gorm:"column:pushoptions"`
	KeepaliveTime              *int              `json:"keepaliveTime" gorm:"column:keepalivetime"`
	AutoBrightness             *bool             `json:"autoBrightness" gorm:"column:autobrightness"`
	Brightness                 *int              `json:"brightness"`
	ManageTimeout              *bool             `json:"manageTimeout" gorm:"column:managetimeout"`
	Timeout                    *int              `json:"timeout"`
	LockVolume                 *bool             `json:"lockVolume" gorm:"column:lockvolume"`
	ManageVolume               *bool             `json:"manageVolume" gorm:"column:managevolume"`
	Volume                     *int              `json:"volume"`
	PasswordMode               *string           `json:"passwordMode" gorm:"column:passwordmode"`
	Orientation                *int              `json:"orientation"`
	RunDefaultLauncher         *bool             `json:"runDefaultLauncher" gorm:"column:rundefaultlauncher"`
	DisableScreenshots         *bool             `json:"disableScreenshots" gorm:"column:disablescreenshots"`
	AutostartForeground        *bool             `json:"autostartForeground" gorm:"column:autostartforeground"`
	TimeZone                   *string           `json:"timeZone" gorm:"column:timezone"`
	AllowedClasses             *string           `json:"allowedClasses" gorm:"column:allowedclasses"`
	NewServerURL               *string           `json:"newServerUrl" gorm:"column:newserverurl"`
	LockSafeSettings           *bool             `json:"lockSafeSettings" gorm:"column:locksafesettings"`
	Permissive                 *bool             `json:"permissive"`
	KioskExit                  *bool             `json:"kioskExit" gorm:"column:kioskexit"`
	ShowWifi                   *bool             `json:"showWifi" gorm:"column:showwifi"`
	MainAppID                  *int              `json:"mainAppId" gorm:"column:mainappid"`
	EventReceivingComponent    *string           `json:"eventReceivingComponent" gorm:"column:eventreceivingcomponent"`
	KioskMode                  bool              `json:"kioskMode" gorm:"column:kioskmode"`
	ContentAppID               *int              `json:"contentAppId" gorm:"column:contentappid"`
	WifiSSID                   *string           `json:"wifiSSID" gorm:"column:wifissid"`
	WifiPassword               *string           `json:"wifiPassword" gorm:"column:wifipassword"`
	WifiSecurityType           *string           `json:"wifiSecurityType" gorm:"column:wifisecuritytype"`
	EncryptDevice              bool              `json:"encryptDevice" gorm:"column:encryptdevice"`
	QRParameters               *string           `json:"qrParameters" gorm:"column:qrparameters"`
	AdminExtras                *string           `json:"adminExtras" gorm:"column:adminextras"`
	MobileEnrollment           bool              `json:"mobileEnrollment" gorm:"column:mobileenrollment"`
	KioskHome                  *bool             `json:"kioskHome" gorm:"column:kioskhome"`
	KioskRecents               *bool             `json:"kioskRecents" gorm:"column:kioskrecents"`
	KioskNotifications         *bool             `json:"kioskNotifications" gorm:"column:kiosknotifications"`
	KioskSystemInfo            *bool             `json:"kioskSystemInfo" gorm:"column:kiosksysteminfo"`
	KioskKeyguard              *bool             `json:"kioskKeyguard" gorm:"column:kioskkeyguard"`
	KioskLockButtons           *bool             `json:"kioskLockButtons" gorm:"column:kiosklockbuttons"`
	KioskScreenOn              *bool             `json:"kioskScreenOn" gorm:"column:kioskscreenon"`
	LauncherURL                *string           `json:"launcherUrl" gorm:"column:launcherurl"`
	Restrictions               *string           `json:"restrictions"`
	UseDefaultDesignSettings   bool              `json:"useDefaultDesignSettings" gorm:"column:usedefaultdesignsettings"`
	BackgroundColor            *string           `json:"backgroundColor" gorm:"column:backgroundcolor"`
	TextColor                  *string           `json:"textColor" gorm:"column:textcolor"`
	BackgroundImageURL         *string           `json:"backgroundImageUrl" gorm:"column:backgroundimageurl"`
	IconSize                   string            `json:"iconSize" gorm:"column:iconsize"`
	DesktopHeader              string            `json:"desktopHeader" gorm:"column:desktopheader"`
	DesktopHeaderTemplate      *string           `json:"desktopHeaderTemplate" gorm:"column:desktopheadertemplate"`
	DisplayStatus              bool              `json:"displayStatus" gorm:"column:displaystatus"`
	QRCodeKey                  *string           `json:"qrCodeKey" gorm:"column:qrcodekey"`
	ApplicationSettings        []json.RawMessage `json:"applicationSettings" gorm:"-"`
	Files                      []json.RawMessage `json:"files" gorm:"-"`
	ApplicationUsageParameters []json.RawMessage `json:"applicationUsageParameters" gorm:"-"`
	Selected                   bool              `json:"selected" gorm:"-"`
	BaseURL                    string            `json:"baseUrl" gorm:"column:base_url"`
	FilesToRemove              []int             `json:"filesToRemove" gorm:"-"`
	DefaultFilePath            *string           `json:"defaultFilePath" gorm:"column:defaultfilepath"`
}

func LegacyConfigurationSearch(baseURL string) func(*gin.Context, *gorm.DB, legacyConsoleAccount) {
	return func(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
		query := legacyConfigurationSearchQuery(database, user, c.Param("value"))
		configurations := make([]legacyConfigurationSearchRow, 0)
		err := query.Select("cfg.*, ?::text AS base_url", baseURL).Find(&configurations).Error
		if err != nil {
			legacyPublicResult(c, err, "legacy-configuration-search")
			return
		}
		for i := range configurations {
			configurations[i].Applications = []json.RawMessage{}
		}
		legacyPublicData(c, configurations)
	}
}

func LegacyConfigurationNames(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	filter, err := legacyLookupFilter(c)
	if err != nil {
		legacyPublicResult(c, err, "legacy-configuration-names")
		return
	}
	query := legacyConfigurationSearchQuery(database, user, filter).Select("cfg.id, cfg.name")
	writeLegacyLookupRows[androidLookupItem](c, query, "legacy-configuration-names")
}

func legacyConfigurationSearchQuery(database *gorm.DB, user legacyConsoleAccount, filter string) *gorm.DB {
	query := database.Table("configurations cfg").Joins("JOIN users u ON u.id = ? AND u.customerid = cfg.customerid", user.ID).
		Where(`cfg.customerid = ? AND (u.allconfigavailable OR EXISTS (
			SELECT 1 FROM userconfigurationaccess access WHERE access.userid = u.id AND access.configurationid = cfg.id
		))`, user.CustomerID).Order("cfg.name")
	if filter != "" {
		pattern := "%" + filter + "%"
		query = query.Where("(cfg.name ILIKE ? OR cfg.description ILIKE ?)", pattern, pattern)
	}
	return query
}

type legacyGroupSearchRow struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	CustomerID int    `json:"customerId" gorm:"column:customerid"`
}

func LegacyGroupSearch(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	query := legacyGroupSearchQuery(database, user, c.Param("value")).Select("g.id, g.name, g.customerid")
	writeLegacyLookupRows[legacyGroupSearchRow](c, query, "legacy-group-search")
}

func LegacyGroupAutocomplete(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	filter, err := legacyLookupFilter(c)
	if err != nil {
		legacyPublicResult(c, err, "legacy-group-autocomplete")
		return
	}
	query := legacyGroupSearchQuery(database, user, filter).Select("g.id, g.name")
	writeLegacyLookupRows[androidLookupItem](c, query, "legacy-group-autocomplete")
}

func legacyGroupSearchQuery(database *gorm.DB, user legacyConsoleAccount, filter string) *gorm.DB {
	query := database.Table("groups g").Joins("JOIN users u ON u.id = ? AND u.customerid = g.customerid", user.ID).
		Where(`g.customerid = ? AND (u.alldevicesavailable OR EXISTS (
			SELECT 1 FROM userdevicegroupsaccess access WHERE access.userid = u.id AND access.groupid = g.id
		))`, user.CustomerID).Order("g.name")
	if filter != "" {
		query = query.Where("g.name ILIKE ?", "%"+filter+"%")
	}
	return query
}

type legacyIconSearchRow struct {
	ID         int     `json:"id"`
	CustomerID int     `json:"customerId" gorm:"column:customerid"`
	Name       string  `json:"name"`
	FileID     int     `json:"fileId" gorm:"column:fileid"`
	FileName   *string `json:"fileName"`
}

func LegacyIconSearch(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	query := database.Table("icons i").
		Select(`i.id, i.customerid, i.name, i.fileid,
			COALESCE(NULLIF(f.description, ''), CASE WHEN f.external THEN f.externalurl ELSE f.filepath END) AS file_name`).
		Joins("LEFT JOIN uploadedfiles f ON i.fileid = f.id AND f.customerid = i.customerid").
		Where("i.customerid = ?", user.CustomerID).Order("i.name")
	if filter := c.Param("value"); filter != "" {
		query = query.Where("i.name ILIKE ?", "%"+filter+"%")
	}
	writeLegacyLookupRows[legacyIconSearchRow](c, query, "legacy-icon-search")
}

type legacyDeviceLookupRow struct {
	ID   int     `json:"id"`
	Name string  `json:"name"`
	IMEI *string `json:"imei"`
	Info *string `json:"info"`
}

func LegacyDeviceAutocomplete(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	filter, err := legacyLookupFilter(c)
	if err != nil {
		legacyPublicResult(c, err, "legacy-device-autocomplete")
		return
	}
	writeLegacyLookupRows[legacyDeviceLookupRow](c, legacyDeviceLookupQuery(database, user, filter, 10), "legacy-device-autocomplete")
}

func legacyDeviceLookupQuery(database *gorm.DB, user legacyConsoleAccount, filter string, limit int) *gorm.DB {
	// Match String.trim() in DeviceDAO before constructing the ILIKE pattern.
	pattern := "%" + strings.TrimFunc(filter, func(r rune) bool { return r <= ' ' }) + "%"
	return database.Raw(`
		SELECT d.id, d.number AS name, d.imei, d.info
		FROM devices d JOIN users u ON u.id = @user AND u.customerid = d.customerid
		WHERE d.customerid = @customer
			AND (u.alldevicesavailable OR EXISTS (
				SELECT 1 FROM devicegroups dg
				JOIN userdevicegroupsaccess access ON access.groupid = dg.groupid AND access.userid = u.id
				WHERE dg.deviceid = d.id
			))
			AND (d.number ILIKE @pattern OR d.imei ILIKE @pattern OR d.infojson ->> 'imei' ILIKE @pattern)
		ORDER BY (CASE WHEN d.number ILIKE @pattern THEN 4 ELSE 0 END
			+ CASE WHEN d.imei ILIKE @pattern THEN 2 ELSE 0 END
			+ CASE WHEN d.infojson ->> 'imei' ILIKE @pattern THEN 1 ELSE 0 END) DESC, d.number
		LIMIT @limit`, sql.Named("user", user.ID), sql.Named("customer", user.CustomerID), sql.Named("pattern", pattern), sql.Named("limit", limit))
}

func legacyLookupFilter(c *gin.Context) (string, error) {
	if c.Request.Method != http.MethodPost {
		return c.Param("value"), nil
	}
	// JAX-RS accepts the filter as the request's plain string entity.
	filter, err := io.ReadAll(c.Request.Body)
	return string(filter), err
}

func writeLegacyLookupRows[T any](c *gin.Context, query *gorm.DB, route string) {
	rows := make([]T, 0)
	if err := query.Find(&rows).Error; err != nil {
		legacyPublicResult(c, err, route)
		return
	}
	legacyPublicData(c, rows)
}
