package handlers

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/netip"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

type androidSyncInfo struct {
	Model           *string              `json:"model,omitempty"`
	Permissions     *[]*int              `json:"permissions,omitempty"`
	Applications    *[]*androidSyncApp   `json:"applications,omitempty"`
	Files           *[]*androidSyncFile  `json:"files,omitempty"`
	DeviceID        *string              `json:"deviceId,omitempty"`
	IMEI            *string              `json:"imei,omitempty"`
	Phone           *string              `json:"phone,omitempty"`
	BatteryLevel    *int                 `json:"batteryLevel,omitempty"`
	BatteryCharging *string              `json:"batteryCharging,omitempty"`
	AndroidVersion  *string              `json:"androidVersion,omitempty"`
	MDMMode         *bool                `json:"mdmMode,omitempty"`
	KioskMode       *bool                `json:"kioskMode,omitempty"`
	Location        *androidSyncLocation `json:"location,omitempty"`
	LauncherType    *string              `json:"launcherType,omitempty"`
	LauncherPackage *string              `json:"launcherPackage,omitempty"`
	DefaultLauncher *bool                `json:"defaultLauncher,omitempty"`
	ICCID           *string              `json:"iccid,omitempty"`
	IMSI            *string              `json:"imsi,omitempty"`
	IMEI2           *string              `json:"imei2,omitempty"`
	Phone2          *string              `json:"phone2,omitempty"`
	ICCID2          *string              `json:"iccid2,omitempty"`
	IMSI2           *string              `json:"imsi2,omitempty"`
	Serial          *string              `json:"serial,omitempty"`
	CPU             *string              `json:"cpu,omitempty"`
	Custom1         *string              `json:"custom1,omitempty"`
	Custom2         *string              `json:"custom2,omitempty"`
	Custom3         *string              `json:"custom3,omitempty"`
}

type androidSyncApp struct {
	ID                 *int              `json:"id"`
	Name               *string           `json:"name"`
	Package            *string           `json:"pkg"`
	Version            *string           `json:"version"`
	VersionCode        int               `json:"versionCode"`
	Arch               *string           `json:"arch"`
	URL                *string           `json:"url"`
	Split              bool              `json:"split"`
	URLArmeabi         *string           `json:"urlArmeabi"`
	URLArm64           *string           `json:"urlArm64"`
	ShowIcon           bool              `json:"showIcon"`
	UseKiosk           bool              `json:"useKiosk"`
	System             bool              `json:"system"`
	Configurations     []json.RawMessage `json:"configurations"`
	LatestVersion      *int              `json:"latestVersion"`
	RunAfterInstall    bool              `json:"runAfterInstall"`
	RunAtBoot          bool              `json:"runAtBoot"`
	SkipVersion        bool              `json:"skipVersion"`
	IconText           string            `json:"iconText,omitempty"`
	Type               *string           `json:"type"`
	IconID             *int              `json:"iconId"`
	Icon               string            `json:"icon,omitempty"`
	ScreenOrder        *int              `json:"screenOrder,omitempty"`
	KeyCode            *int              `json:"keyCode,omitempty"`
	Bottom             bool              `json:"bottom"`
	LongTap            bool              `json:"longTap"`
	Intent             *string           `json:"intent"`
	Remove             bool              `json:"remove"`
	Selected           bool              `json:"selected"`
	CustomerID         int               `json:"customerId"`
	CustomerName       *string           `json:"customerName"`
	CommonApplication  bool              `json:"commonApplication"`
	Common             bool              `json:"common"`
	DeletionProhibited bool              `json:"deletionProhibited"`
	Outdated           bool              `json:"outdated"`
	LatestVersionText  *string           `json:"latestVersionText"`
	UsedVersionID      *int              `json:"usedVersionId"`
	FilePath           *string           `json:"filePath"`
	Action             int               `json:"action"`
}

func (app *androidSyncApp) UnmarshalJSON(data []byte) error {
	type wireApp androidSyncApp
	value := wireApp{Configurations: []json.RawMessage{}}
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	if value.Type != nil && *value.Type != "app" && *value.Type != "web" && *value.Type != "intent" {
		return errors.New("invalid Android application type")
	}
	value.Common = value.CommonApplication
	*app = androidSyncApp(value)
	return nil
}

type androidSyncFile struct {
	Path       *string `json:"path"`
	Remove     bool    `json:"remove"`
	LastUpdate *int64  `json:"lastUpdate"`
}

type androidSyncLocation struct {
	Lat       *float64 `json:"lat"`
	Lon       *float64 `json:"lon"`
	Timestamp *int64   `json:"ts"`
}

type androidSyncDevice struct {
	ID              int
	CustomerID      int `gorm:"column:customerid"`
	ConfigurationID int `gorm:"column:configurationid"`
	Info            *string
	IMEIUpdate      *int64 `gorm:"column:imeiupdatets"`
}

// AndroidSyncInfo accepts the telemetry payload sent by the legacy launcher.
func AndroidSyncInfo(resolveIP func(*http.Request) netip.Addr) gin.HandlerFunc {
	return func(c *gin.Context) {
		info := &androidSyncInfo{Permissions: &[]*int{}, Applications: &[]*androidSyncApp{}, Files: &[]*androidSyncFile{}}
		if err := json.NewDecoder(c.Request.Body).Decode(&info); err != nil {
			c.Status(http.StatusBadRequest)
			return
		}
		if info == nil || db.DB == nil {
			androidSyncResponse(c, "error.internal.server")
			return
		}
		address := resolveIP(c.Request)
		var publicIP string
		if address.IsValid() {
			publicIP = address.String()
		}
		database := db.DB.WithContext(c.Request.Context()).Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
		err := database.Transaction(func(tx *gorm.DB) error {
			return saveAndroidSyncInfo(tx, info, publicIP)
		})
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			androidSyncResponse(c, "error.notfound.device")
		case err != nil:
			log.Printf("[android-sync-info] save failed (%T)", err)
			androidSyncResponse(c, "error.internal.server")
		default:
			if publicIP != "" {
				c.Header("X-IP-Address", publicIP)
			}
			androidSyncResponse(c, "")
		}
	}
}

func androidSyncResponse(c *gin.Context, message string) {
	if message != "" {
		c.JSON(http.StatusOK, gin.H{"status": "ERROR", "message": message, "data": nil})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "OK", "message": nil, "data": nil})
}

func saveAndroidSyncInfo(tx *gorm.DB, info *androidSyncInfo, publicIP string) error {
	device, err := loadAndroidSyncDevice(tx, info.DeviceID)
	if err != nil {
		return err
	}

	now := time.Now().UnixMilli()
	if device.Info != nil && info.IMEI != nil {
		var previous androidSyncInfo
		if json.Unmarshal([]byte(*device.Info), &previous) == nil && previous.IMEI != nil && *previous.IMEI != *info.IMEI {
			device.IMEIUpdate = &now
		}
	}
	payload, err := json.Marshal(info)
	if err != nil {
		return err
	}
	if err := tx.Exec(`
		UPDATE devices SET info = ?, infojson = CAST(? AS jsonb),
			lastupdate = CAST(EXTRACT(EPOCH FROM statement_timestamp()) * 1000 AS bigint),
			enrolltime = COALESCE(enrolltime, CAST(EXTRACT(EPOCH FROM statement_timestamp()) * 1000 AS bigint)),
			imeiupdatets = ?, publicip = ?, custom1 = COALESCE(?, custom1),
			custom2 = COALESCE(?, custom2), custom3 = COALESCE(?, custom3),
			oldnumber = CASE WHEN number = ? THEN NULL ELSE oldnumber END
		WHERE id = ?`, string(payload), string(payload), device.IMEIUpdate, publicIP,
		info.Custom1, info.Custom2, info.Custom3, info.DeviceID, device.ID).Error; err != nil {
		return err
	}

	// Java treats status and location updates as independent event handlers.
	// Use savepoints to preserve the telemetry write if either handler fails.
	if err := tx.Transaction(func(savepoint *gorm.DB) error {
		return saveAndroidSyncStatuses(savepoint, device, info)
	}); err != nil {
		log.Printf("[android-sync-info] update statuses failed (%T)", err)
	}
	if info.Location != nil && info.Location.Lat != nil && info.Location.Lon != nil {
		if err := tx.Transaction(func(savepoint *gorm.DB) error {
			return saveAndroidSyncLocation(savepoint, device, info.Location, now)
		}); err != nil {
			log.Printf("[android-sync-info] update location failed (%T)", err)
		}
	}
	return nil
}

func loadAndroidSyncDevice(tx *gorm.DB, number *string) (androidSyncDevice, error) {
	device, _, err := findAndroidSyncDeviceByNumber(tx, number)
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return device, err
	}
	return createSingleTenantAndroidSyncDevice(tx, number)
}

func androidSyncDeviceRows(tx *gorm.DB) *gorm.DB {
	return tx.Table("devices").Select("id, customerid, configurationid, info, imeiupdatets").
		Clauses(clause.Locking{Strength: "UPDATE"})
}

func findAndroidSyncDeviceByNumber(tx *gorm.DB, number *string) (androidSyncDevice, bool, error) {
	var device androidSyncDevice
	if err := androidSyncDeviceRows(tx).Where("number = ?", number).Take(&device).Error; !errors.Is(err, gorm.ErrRecordNotFound) {
		return device, false, err
	}
	var oldMatches []androidSyncDevice
	if err := androidSyncDeviceRows(tx).Where("oldnumber = ?", number).Limit(2).Find(&oldMatches).Error; err != nil {
		return device, false, err
	}
	switch len(oldMatches) {
	case 1:
		return oldMatches[0], true, nil
	case 2:
		return device, false, errors.New("multiple Android devices have the same old number")
	default:
		return device, false, gorm.ErrRecordNotFound
	}
}

func isAndroidSyncMultiTenant(tx *gorm.DB) (bool, error) {
	var multiTenant bool
	err := tx.Raw("SELECT EXISTS (SELECT 1 FROM customers WHERE id > 1)").Scan(&multiTenant).Error
	return multiTenant, err
}

type androidSyncCreationSettings struct {
	CustomerID int  `gorm:"column:customerid"`
	Enabled    bool `gorm:"column:createnewdevices"`
	ConfigID   *int `gorm:"column:newdeviceconfigurationid"`
	GroupID    *int `gorm:"column:newdevicegroupid"`
}

func loadAndroidSyncCreationSettings(tx *gorm.DB, customerID int) (androidSyncCreationSettings, error) {
	var settings androidSyncCreationSettings
	err := tx.Table("settings").Select("customerid, createnewdevices, newdeviceconfigurationid, newdevicegroupid").
		Where("customerid = ?", customerID).Take(&settings).Error
	return settings, err
}

func createSingleTenantAndroidSyncDevice(tx *gorm.DB, number *string) (androidSyncDevice, error) {
	var device androidSyncDevice
	multiTenant, err := isAndroidSyncMultiTenant(tx)
	if err != nil {
		return device, err
	}
	if multiTenant {
		return device, gorm.ErrRecordNotFound
	}
	settings, err := loadAndroidSyncCreationSettings(tx, 1)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return device, errors.New("missing Android device creation settings")
	}
	if err != nil {
		return device, err
	}
	if !settings.Enabled {
		return device, gorm.ErrRecordNotFound
	}
	var groups []int
	if settings.GroupID != nil {
		groups = []int{*settings.GroupID}
	}
	return insertAndroidSyncDevice(tx, number, settings.CustomerID, settings.ConfigID, groups)
}

func insertAndroidSyncDevice(tx *gorm.DB, number *string, customerID int, configID *int, groups []int) (androidSyncDevice, error) {
	var device androidSyncDevice
	result := tx.Raw(`INSERT INTO devices (number, lastupdate, configurationid, customerid)
		VALUES (?, 0, ?, ?) ON CONFLICT (number) DO NOTHING
		RETURNING id, customerid, configurationid, info, imeiupdatets`, number, configID, customerID).Scan(&device)
	if result.Error != nil {
		return device, result.Error
	}
	if result.RowsAffected == 0 {
		err := androidSyncDeviceRows(tx).Where("number = ?", number).Take(&device).Error
		return device, err
	}
	for _, groupID := range groups {
		if err := tx.Exec("INSERT INTO devicegroups (deviceid, groupid) VALUES (?, ?)", device.ID, groupID).Error; err != nil {
			return device, err
		}
	}
	return device, nil
}

func saveAndroidSyncLocation(tx *gorm.DB, device androidSyncDevice, location *androidSyncLocation, now int64) error {
	return saveAndroidLocation(tx, device, location, now, "sync")
}

func saveAndroidLocation(tx *gorm.DB, device androidSyncDevice, location *androidSyncLocation, now int64, source string) error {
	var available bool
	if err := tx.Raw(`SELECT to_regclass('plugin_devicelocation_latest') IS NOT NULL
		AND to_regclass('plugin_devicelocation_history') IS NOT NULL`).Scan(&available).Error; err != nil || !available {
		return err
	}
	if location.Timestamp != nil {
		now = *location.Timestamp
	}
	if err := tx.Exec(`INSERT INTO plugin_devicelocation_latest (customerid, deviceid, lat, lon, ts, source)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (deviceid) DO UPDATE
		SET lat = EXCLUDED.lat, lon = EXCLUDED.lon, ts = EXCLUDED.ts, source = EXCLUDED.source`,
		device.CustomerID, device.ID, *location.Lat, *location.Lon, now, source).Error; err != nil {
		return err
	}
	return tx.Exec(`INSERT INTO plugin_devicelocation_history (customerid, deviceid, lat, lon, ts, source)
		VALUES (?, ?, ?, ?, ?, ?)`, device.CustomerID, device.ID, *location.Lat, *location.Lon, now, source).Error
}
