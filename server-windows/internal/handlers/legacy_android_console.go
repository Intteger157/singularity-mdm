package handlers

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type legacyConsoleAccount struct {
	ID            int
	CustomerID    int
	RoleID        int
	SuperAdmin    bool
	Token         string
	PasswordReset bool
	Allowed       bool
}

func authenticateLegacyConsole(c *gin.Context, jwtSecret, permission string) (*gorm.DB, legacyConsoleAccount, bool) {
	subject, ok := legacyConsoleSubject(c, jwtSecret)
	if !ok {
		c.Status(http.StatusForbidden)
		return nil, legacyConsoleAccount{}, false
	}
	database := legacyRequestDB(c)
	if database == nil {
		c.Status(http.StatusServiceUnavailable)
		return nil, legacyConsoleAccount{}, false
	}
	for _, column := range []string{"u.login", "u.email"} {
		var users []legacyConsoleAccount
		err := database.Table("users u").Joins("JOIN userroles r ON r.id = u.userroleid").
			Select(`u.id, u.customerid AS customer_id, r.id AS role_id, r.superadmin AS super_admin,
				u.authtoken AS token, u.passwordreset AS password_reset,
				(? = '' OR r.superadmin OR EXISTS (
					SELECT 1 FROM userrolepermissions urp JOIN permissions p ON p.id = urp.permissionid
					WHERE urp.roleid = r.id AND LOWER(p.name) = LOWER(?)
				)) AS allowed`, permission, permission).
			Where("LOWER("+column+") = LOWER(?)", subject.Login).Limit(2).Scan(&users).Error
		if err != nil {
			legacyPublicResult(c, err, "legacy-console-auth")
			return nil, legacyConsoleAccount{}, false
		}
		if len(users) == 0 {
			continue
		}
		if len(users) != 1 || users[0].PasswordReset ||
			subtle.ConstantTimeCompare([]byte(users[0].Token), []byte(subject.AuthToken)) != 1 {
			break
		}
		return database, users[0], true
	}
	c.Status(http.StatusForbidden)
	return nil, legacyConsoleAccount{}, false
}

// LegacyAndroidConsolePlugin checks the Java bearer token, role and plugin status.
func LegacyAndroidConsolePlugin(jwtSecret, plugin, permission string) func(func(*gin.Context, *gorm.DB, int)) gin.HandlerFunc {
	return func(handler func(*gin.Context, *gorm.DB, int)) gin.HandlerFunc {
		return LegacyConsolePlugin(jwtSecret, plugin, permission)(func(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
			handler(c, database, user.CustomerID)
		})
	}
}

func LegacyConsolePlugin(jwtSecret, plugin, permission string) func(func(*gin.Context, *gorm.DB, legacyConsoleAccount)) gin.HandlerFunc {
	return legacyConsolePlugin(jwtSecret, plugin, permission, false)
}

func LegacyConsolePluginExport(jwtSecret, plugin, permission string) func(func(*gin.Context, *gorm.DB, legacyConsoleAccount)) gin.HandlerFunc {
	return legacyConsolePlugin(jwtSecret, plugin, permission, true)
}

func legacyConsolePlugin(jwtSecret, plugin, permission string, export bool) func(func(*gin.Context, *gorm.DB, legacyConsoleAccount)) gin.HandlerFunc {
	return func(handler func(*gin.Context, *gorm.DB, legacyConsoleAccount)) gin.HandlerFunc {
		return func(c *gin.Context) {
			database, user, ok := authenticateLegacyConsole(c, jwtSecret, permission)
			if !ok {
				return
			}
			switch err := requireAndroidPlugin(database, user.CustomerID, plugin); {
			case errors.Is(err, errAndroidPluginDisabled):
				c.Status(http.StatusNotFound)
			case err != nil:
				legacyPublicResult(c, err, "android-console-plugin")
			case !user.Allowed && export:
				c.Status(http.StatusForbidden)
			case !user.Allowed:
				androidSyncResponse(c, "error.permission.denied")
			default:
				c.Header("Cache-Control", "no-store")
				handler(c, database, user)
			}
		}
	}
}

type androidRemoteSettings struct {
	CustomerID int    `json:"-" gorm:"column:customerid"`
	ServerURL  string `json:"serverUrl" gorm:"column:serverurl"`
	Secret     string `json:"serverSecret" gorm:"column:serversecret"`
}

func LegacyAndroidRemoteSettings(c *gin.Context, database *gorm.DB, customerID int) {
	var settings androidRemoteSettings
	err := database.Table("plugin_deviceremote_settings").Where("customerid = ?", customerID).Take(&settings).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		legacyPublicResult(c, err, "android-remote-settings")
		return
	}
	legacyPublicData(c, settings)
}

func LegacyAndroidSaveRemoteSettings(c *gin.Context, database *gorm.DB, customerID int) {
	settings := androidRemoteSettings{CustomerID: customerID}
	if err := json.NewDecoder(c.Request.Body).Decode(&settings); err != nil && !errors.Is(err, io.EOF) {
		c.Status(http.StatusBadRequest)
		return
	}
	settings.ServerURL = normalizeAndroidRemoteURL(settings.ServerURL)
	settings.Secret = trimAndroidRemoteText(settings.Secret)
	if settings.ServerURL == "" {
		androidSyncResponse(c, "Remote server URL is required")
		return
	}
	err := database.Table("plugin_deviceremote_settings").Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "customerid"}},
		DoUpdates: clause.AssignmentColumns([]string{"serverurl", "serversecret"}),
	}).Create(&settings).Error
	legacyPublicResult(c, err, "android-remote-settings")
}

func LegacyAndroidRemoteStatus(c *gin.Context, database *gorm.DB, customerID int) {
	device, err := legacyConsoleAndroidDevice(c, database, customerID)
	if err != nil {
		legacyPublicResult(c, err, "android-remote-status")
		return
	}
	view, err := readAndroidRemoteSession(database, device)
	if err != nil {
		legacyPublicResult(c, err, "android-remote-status")
		return
	}
	legacyPublicData(c, view)
}

func LegacyAndroidResetStatus(c *gin.Context, database *gorm.DB, customerID int) {
	device, err := legacyConsoleAndroidDevice(c, database, customerID)
	if err != nil {
		legacyPublicResult(c, err, "android-reset-status")
		return
	}
	var status struct {
		ID            int     `json:"id"`
		CustomerID    int     `json:"customerId" gorm:"column:customerid"`
		DeviceID      int     `json:"deviceId" gorm:"column:deviceid"`
		FactoryReset  bool    `json:"factoryReset" gorm:"column:factoryreset"`
		Reboot        bool    `json:"reboot"`
		Lock          bool    `json:"lock"`
		LockMessage   *string `json:"lockMessage" gorm:"column:lockmessage"`
		PasswordReset *string `json:"passwordReset" gorm:"column:passwordreset"`
	}
	err = database.Table("plugin_devicereset_status").Where("deviceid = ? AND customerid = ?", device.ID, customerID).Take(&status).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			androidSyncResponse(c, "")
		} else {
			legacyPublicResult(c, err, "android-reset-status")
		}
		return
	}
	legacyPublicData(c, status)
}

func LegacyAndroidConsoleDeviceInfoSettings(c *gin.Context, database *gorm.DB, customerID int) {
	settings := struct {
		ID                 *int `json:"id"`
		DataPreservePeriod int  `json:"dataPreservePeriod" gorm:"column:datapreserveperiod"`
		IntervalMins       int  `json:"intervalMins" gorm:"column:intervalmins"`
		SendData           bool `json:"sendData" gorm:"column:senddata"`
	}{DataPreservePeriod: 30, IntervalMins: 15}
	err := database.Table("plugin_deviceinfo_settings").Where("customerid = ?", customerID).Take(&settings).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		legacyPublicResult(c, err, "android-console-device-info-settings")
		return
	}
	legacyPublicData(c, settings)
}

func legacyConsoleAndroidDevice(c *gin.Context, database *gorm.DB, customerID int) (androidSyncDevice, error) {
	var device androidSyncDevice
	deviceID, err := strconv.ParseInt(c.Param("deviceId"), 10, 32)
	if err != nil {
		return device, gorm.ErrRecordNotFound
	}
	err = database.Table("devices").Select("id, customerid").
		Where("id = ? AND customerid = ?", deviceID, customerID).Take(&device).Error
	return device, err
}
