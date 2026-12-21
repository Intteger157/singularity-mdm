package handlers

import (
	"crypto/rand"
	"errors"
	"log"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/androidpush"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type LegacyAndroidCommands struct {
	broker      *androidpush.MQTT
	mqttPending bool
}

func NewLegacyAndroidCommands() LegacyAndroidCommands {
	address := os.Getenv("GO_ANDROID_MQTT_URL")
	if os.Getenv("GO_ANDROID_BACKGROUND_ENABLED") == "true" {
		return LegacyAndroidCommands{mqttPending: address != ""}
	}
	return LegacyAndroidCommands{broker: androidpush.ConnectMQTT(address, os.Getenv("GO_ANDROID_MQTT_USER"), os.Getenv("GO_ANDROID_MQTT_PASSWORD"))}
}

type legacyCommandDevice struct {
	ID      int
	Number  string
	Payload *string `gorm:"-"`
}

type legacyCommand struct {
	MessageType string
	Payload     *string
}

func (commands LegacyAndroidCommands) mutate(database *gorm.DB, command legacyCommand, mutate func(*gorm.DB) ([]legacyCommandDevice, error)) error {
	var targets []legacyCommandDevice
	err := database.Transaction(func(tx *gorm.DB) error {
		var err error
		targets, err = mutate(tx)
		if err != nil || len(targets) == 0 {
			return err
		}
		ids := make([]int, 0, len(targets))
		for _, device := range targets {
			if device.Payload != nil {
				if err := androidpush.Enqueue(tx, command.MessageType, device.Payload, []int{device.ID}, commands.mqttPending); err != nil {
					return err
				}
				continue
			}
			ids = append(ids, device.ID)
		}
		return androidpush.Enqueue(tx, command.MessageType, command.Payload, ids, commands.mqttPending)
	})
	if err != nil || !commands.broker.Connected() {
		return err
	}
	for _, device := range targets {
		payload := command.Payload
		if device.Payload != nil {
			payload = device.Payload
		}
		if err := commands.broker.Publish(device.Number, command.MessageType, payload); err != nil && !androidpush.InvalidMessage(err) {
			log.Print("[legacy-android-commands] MQTT publish failed, command queued for polling")
			break
		}
	}
	return nil
}

func legacyCommandTargets(query *gorm.DB) ([]legacyCommandDevice, error) {
	var devices []legacyCommandDevice
	err := query.Select("d.id, COALESCE(d.oldnumber, d.number) AS number").Order("d.id").
		Clauses(clause.Locking{Strength: "KEY SHARE", Table: clause.Table{Name: "d"}}).Find(&devices).Error
	return devices, err
}

func legacyCommandTarget(tx *gorm.DB, user legacyConsoleAccount, deviceID int) ([]legacyCommandDevice, error) {
	devices, err := legacyCommandTargets(legacyDeviceScope(tx, user).Where("d.id = ?", deviceID))
	if err == nil && len(devices) == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return devices, err
}

func (commands LegacyAndroidCommands) Reset(action string) func(*gin.Context, *gorm.DB, legacyConsoleAccount) {
	return func(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
		var request struct {
			DeviceID    int
			LockMessage *string
			Password    *string
		}
		if !decodeLegacyJSON(c, &request) {
			return
		}
		if request.DeviceID <= 0 {
			androidSyncResponse(c, "Device id is required")
			return
		}
		values := map[string]any{"customerid": user.CustomerID, "deviceid": request.DeviceID}
		switch action {
		case "lock":
			values["lock"], values["lockmessage"] = true, request.LockMessage
		case "unlock":
			values["lock"], values["lockmessage"] = false, nil
		case "reset":
			values["factoryreset"] = true
		case "reboot":
			values["reboot"] = true
		case "password":
			if request.Password == nil || strings.TrimSpace(*request.Password) == "" {
				androidSyncResponse(c, "Password is required")
				return
			}
			values["passwordreset"] = request.Password
		}
		err := commands.mutate(database, legacyCommand{MessageType: "configUpdated"}, func(tx *gorm.DB) ([]legacyCommandDevice, error) {
			targets, err := legacyCommandTarget(tx, user, request.DeviceID)
			if err != nil {
				return nil, err
			}
			if err := legacyConsoleUpsert(tx, "plugin_devicereset_status", values, "deviceid"); err != nil {
				return nil, err
			}
			auditAction := map[string]string{"lock": "device.lock", "reset": "device.reset", "password": "password.reset"}[action]
			return targets, auditLegacyConsoleMutation(c, tx, user, auditAction, gin.H{"deviceId": request.DeviceID})
		})
		legacyPublicResult(c, err, "legacy-android-reset")
	}
}

func (commands LegacyAndroidCommands) InventoryScan(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	request := struct{ DeviceNumber string }{DeviceNumber: c.Param("deviceNumber")}
	if c.Request.Method == "POST" && !decodeLegacyJSON(c, &request) {
		return
	}
	if request.DeviceNumber == "" {
		androidSyncResponse(c, "deviceNumber is required")
		return
	}
	err := commands.mutate(database, legacyCommand{MessageType: "inventoryScan"}, func(tx *gorm.DB) ([]legacyCommandDevice, error) {
		targets, err := legacyCommandTargets(legacyDeviceScope(tx, user).Where("d.number = ?", request.DeviceNumber))
		if err == nil && len(targets) == 0 {
			return nil, gorm.ErrRecordNotFound
		}
		return targets, err
	})
	legacyPublicResult(c, err, "legacy-android-inventory-scan")
}

var errLegacyRemoteURL = errors.New("Configure the remote server URL in plugin settings first")

func (commands LegacyAndroidCommands) Remote(start bool) func(*gin.Context, *gorm.DB, legacyConsoleAccount) {
	return func(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
		var request struct{ DeviceID int }
		if !decodeLegacyJSON(c, &request) {
			return
		}
		if request.DeviceID <= 0 {
			androidSyncResponse(c, "Device id is required")
			return
		}
		device := androidSyncDevice{ID: request.DeviceID, CustomerID: user.CustomerID}
		var view androidRemoteSessionView
		err := commands.mutate(database, legacyCommand{MessageType: "configUpdated"}, func(tx *gorm.DB) ([]legacyCommandDevice, error) {
			targets, err := legacyCommandTarget(tx, user, request.DeviceID)
			if err != nil {
				return nil, err
			}
			now := time.Now().UnixMilli()
			if start {
				var settings androidRemoteSettings
				err := tx.Table("plugin_deviceremote_settings").Where("customerid = ?", user.CustomerID).Take(&settings).Error
				if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && strings.TrimSpace(settings.ServerURL) == "") {
					return nil, errLegacyRemoteURL
				}
				if err != nil {
					return nil, err
				}
				values := map[string]any{"deviceid": request.DeviceID, "customerid": user.CustomerID, "status": "pending", "agentstatus": nil,
					"sessionid": rand.Text()[:8], "password": rand.Text()[:4],
					"requestedat": now, "updatedat": now}
				if err := legacyConsoleUpsert(tx, "plugin_deviceremote_session", values, "deviceid"); err != nil {
					return nil, err
				}
			} else {
				result := androidRemoteSessionQuery(tx, device).UpdateColumns(map[string]any{"status": "stopped", "updatedat": now})
				if result.Error != nil {
					return nil, result.Error
				}
				if result.RowsAffected == 0 {
					targets = nil
				}
			}
			view, err = readAndroidRemoteSession(tx, device)
			return targets, err
		})
		switch {
		case errors.Is(err, errLegacyRemoteURL):
			androidSyncResponse(c, err.Error())
		case err != nil:
			legacyPublicResult(c, err, "legacy-android-remote")
		default:
			legacyPublicData(c, view)
		}
	}
}

func (commands LegacyAndroidCommands) SaveDeviceInfoSettings(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	settings := struct {
		DataPreservePeriod int
		IntervalMins       int
		SendData           bool
	}{DataPreservePeriod: 30, IntervalMins: 15}
	if !decodeLegacyJSON(c, &settings) {
		return
	}
	err := commands.mutate(database, legacyCommand{MessageType: "configUpdated"}, func(tx *gorm.DB) ([]legacyCommandDevice, error) {
		values := map[string]any{"customerid": user.CustomerID, "datapreserveperiod": settings.DataPreservePeriod,
			"intervalmins": settings.IntervalMins, "senddata": settings.SendData}
		if err := legacyConsoleUpsert(tx, "plugin_deviceinfo_settings", values, "customerid"); err != nil {
			return nil, err
		}
		return legacyCommandTargets(tx.Table("devices d").Where("d.customerid = ?", user.CustomerID))
	})
	legacyPublicResult(c, err, "legacy-device-info-settings-write")
}

func (commands LegacyAndroidCommands) NotifyApplicationSettings(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	id, ok := parseLegacyRouteID(c, "id")
	if !ok {
		return
	}
	err := commands.mutate(database, legacyCommand{MessageType: "appConfigUpdated"}, func(tx *gorm.DB) ([]legacyCommandDevice, error) {
		return legacyCommandTarget(tx, user, id)
	})
	legacyPublicResult(c, err, "legacy-device-application-settings-notify")
}
