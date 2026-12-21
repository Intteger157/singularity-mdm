package handlers

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type androidPushMessage struct {
	MessageType string  `json:"messageType"`
	Payload     *string `json:"payload"`
}

// AndroidNotifications serves periodic polling from the existing Java push queue.
func AndroidNotifications(c *gin.Context) {
	LegacyPublicCORS(c)
	if db.DB == nil {
		androidSyncResponse(c, "error.internal.server")
		return
	}

	number := c.Param("deviceNumber")
	messages := make([]androidPushMessage, 0)
	database := db.DB.WithContext(c.Request.Context()).Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
	err := database.Transaction(func(tx *gorm.DB) error {
		device, _, err := findAndroidSyncDeviceByNumber(tx, &number)
		if err != nil {
			return err
		}
		return claimAndroidPushMessages(tx, device.ID, &messages)
	})
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		androidSyncResponse(c, "error.notfound.device")
	case err != nil:
		log.Printf("[android-notifications] poll failed (%T)", err)
		androidSyncResponse(c, "error.internal.server")
	default:
		c.JSON(http.StatusOK, gin.H{"status": "OK", "message": nil, "data": messages})
	}
}

func claimAndroidPushMessages(tx *gorm.DB, deviceID int, messages *[]androidPushMessage) error {
	// Return only rows this poll marks as delivered. Java retains them for status and cleanup.
	return tx.Raw(`
		WITH delivered AS (
			UPDATE pendingpushes AS pending
			SET status = 1, sendtime = EXTRACT(EPOCH FROM NOW()) * 1000
			FROM pushmessages AS message
			WHERE pending.messageid = message.id AND pending.status = 0 AND message.deviceid = ?
			RETURNING message.messagetype AS message_type, message.payload, pending.createtime, pending.id
		)
		SELECT message_type, payload FROM delivered ORDER BY createtime, id`, deviceID).Scan(messages).Error
}
