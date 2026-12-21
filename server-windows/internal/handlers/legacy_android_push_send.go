package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type legacyPushRequest struct {
	Broadcast       bool
	Groups          []string
	DeviceNumbers   []string
	Scope           string
	DeviceNumber    string
	GroupID         int
	ConfigurationID int
	Message         string
	MessageType     string
	Payload         *string
}

func (commands LegacyAndroidCommands) Send(kind string) func(*gin.Context, *gorm.DB, legacyConsoleAccount) {
	return func(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
		var input legacyPushRequest
		if !decodeLegacyJSON(c, &input) {
			return
		}
		if kind == "messaging" {
			if utf8.RuneCountInString(input.Message) > 5000 {
				c.Status(http.StatusBadRequest)
				return
			}
			input.MessageType, input.Payload = "textMessage", nil
		}
		if input.Payload != nil && strings.TrimSpace(*input.Payload) == "" {
			input.Payload = nil
		}
		if input.MessageType == "" || utf8.RuneCountInString(input.MessageType) > 50 ||
			(input.Payload != nil && !json.Valid([]byte(*input.Payload))) {
			c.Status(http.StatusBadRequest)
			return
		}
		err := commands.mutate(database, legacyCommand{MessageType: input.MessageType, Payload: input.Payload}, func(tx *gorm.DB) ([]legacyCommandDevice, error) {
			query := legacyDeviceScope(tx, user)
			if kind == "api" {
				if !input.Broadcast {
					query = query.Where("(d.number IN (?) OR EXISTS (SELECT 1 FROM devicegroups dg JOIN groups g ON g.id = dg.groupid AND g.customerid = d.customerid WHERE dg.deviceid = d.id AND g.name IN (?)))", input.DeviceNumbers, input.Groups)
				}
			} else {
				switch input.Scope {
				case "device":
					if input.DeviceNumber == "" {
						return nil, legacyRejection("Empty device number")
					}
					query = query.Where("d.number = ?", input.DeviceNumber)
				case "group":
					if input.GroupID <= 0 {
						return nil, legacyRejection("Empty group id")
					}
					query = query.Where("EXISTS (SELECT 1 FROM devicegroups dg WHERE dg.deviceid = d.id AND dg.groupid = ?)", input.GroupID)
				case "configuration":
					if input.ConfigurationID <= 0 {
						return nil, legacyRejection("Empty configuration id")
					}
					query = query.Where("d.configurationid = ?", input.ConfigurationID)
				case "all":
				default:
					return nil, legacyRejection("Invalid scope")
				}
			}
			targets, err := legacyCommandTargets(query)
			if err != nil {
				return nil, err
			}
			if kind != "api" && input.Scope == "device" && len(targets) == 0 {
				return nil, gorm.ErrRecordNotFound
			}
			now := time.Now().UnixMilli()
			for i := range targets {
				device := &targets[i]
				switch kind {
				case "messaging":
					var id int
					err := tx.Raw("INSERT INTO plugin_messaging_messages (customerid, deviceid, ts, message, status) VALUES (?, ?, ?, ?, 0) RETURNING id",
						user.CustomerID, device.ID, now, input.Message).Row().Scan(&id)
					if err != nil {
						return nil, err
					}
					payload, err := json.Marshal(gin.H{"id": id, "text": strings.TrimSpace(input.Message)})
					if err != nil {
						return nil, err
					}
					value := string(payload)
					device.Payload = &value
				case "push":
					err := tx.Exec("INSERT INTO plugin_push_messages (customerid, deviceid, ts, messagetype, payload) VALUES (?, ?, ?, ?, ?)",
						user.CustomerID, device.ID, now, input.MessageType, input.Payload).Error
					if err != nil {
						return nil, err
					}
				}
			}
			return targets, nil
		})
		writeLegacyAction(c, err, "legacy-android-send-"+kind)
	}
}
