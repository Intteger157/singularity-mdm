package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var errAndroidPluginDisabled = errors.New("Android plugin disabled")
var errLegacyDatabaseUnavailable = errors.New("database unavailable")

func requireAndroidPlugin(tx *gorm.DB, customerID int, identifier string) error {
	var enabled bool
	err := tx.Raw(`SELECT EXISTS (
		SELECT 1 FROM plugins p WHERE p.identifier = ? AND p.disabled = false
		AND NOT EXISTS (SELECT 1 FROM pluginsdisabled d WHERE d.pluginid = p.id AND d.customerid = ?)
	)`, identifier, customerID).Scan(&enabled).Error
	if err != nil {
		return err
	}
	if !enabled {
		return errAndroidPluginDisabled
	}
	return nil
}

type AndroidResetAcknowledgement int

const (
	AndroidFactoryResetAcknowledged AndroidResetAcknowledgement = iota
	AndroidRebootAcknowledged
	AndroidPasswordResetAcknowledged
)

func (action AndroidResetAcknowledgement) Handler(c *gin.Context) {
	var payload map[string]json.RawMessage
	if err := json.NewDecoder(c.Request.Body).Decode(&payload); err != nil && !errors.Is(err, io.EOF) {
		c.Status(http.StatusBadRequest)
		return
	}
	database := legacyRequestDB(c)
	if database == nil {
		legacyPublicResult(c, errLegacyDatabaseUnavailable, "android-reset-ack")
		return
	}

	number := c.Param("number")
	err := database.Transaction(func(tx *gorm.DB) error {
		device, _, err := findAndroidSyncDeviceByNumber(tx, &number)
		if err != nil {
			return err
		}
		status := tx.Table("plugin_devicereset_status").Where("deviceid = ? AND customerid = ?", device.ID, device.CustomerID)
		switch action {
		case AndroidFactoryResetAcknowledged:
			return status.UpdateColumn("factoryreset", false).Error
		case AndroidRebootAcknowledged:
			return status.UpdateColumn("reboot", false).Error
		case AndroidPasswordResetAcknowledged:
			return status.UpdateColumn("passwordreset", nil).Error
		default:
			return errors.New("invalid reset acknowledgement")
		}
	})
	legacyPublicResult(c, err, "android-reset-ack")
}

func androidPluginDevice(c *gin.Context, identifier string) (*gorm.DB, androidSyncDevice, error) {
	database := legacyRequestDB(c)
	if database == nil {
		return nil, androidSyncDevice{}, errLegacyDatabaseUnavailable
	}
	device, err := lookupCurrentAndroidDevice(database, c.Param("deviceNumber"))
	if err != nil {
		return nil, device, err
	}
	return database, device, requireAndroidPlugin(database, device.CustomerID, identifier)
}
