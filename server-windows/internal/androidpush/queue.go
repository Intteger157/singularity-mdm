package androidpush

import (
	"context"
	"errors"
	"log"
	"time"

	"gorm.io/gorm"
)

const expiredPendingAge = time.Hour
const deliveredAge = 7 * 24 * time.Hour

// Enqueue stores the polling message and any MQTT work in the caller's transaction.
func Enqueue(tx *gorm.DB, messageType string, payload *string, ids []int, mqttPending bool) error {
	if len(ids) == 0 {
		return nil
	}
	const messages = `WITH messages AS (
		INSERT INTO pushmessages (messagetype, payload, deviceid)
		SELECT ?, ?, id FROM devices WHERE id IN (?) RETURNING id
	)`
	const polling = `INSERT INTO pendingpushes (messageid, status, createtime) SELECT id, 0, ? FROM messages`
	query := messages + " " + polling
	if mqttPending {
		query = messages + ", polling AS (" + polling + ` RETURNING messageid)
			INSERT INTO hmdm_android_mqtt_queue (messageid) SELECT messageid FROM polling`
	}
	return tx.Exec(query, messageType, payload, ids, time.Now().UnixMilli()).Error
}

type queuedMessage struct {
	ID          int
	Number      string
	MessageType string
	Payload     *string
	Attempts    int
}

func processMQTT(ctx context.Context, database *gorm.DB, now time.Time, publish func(string, string, *string) error) (bool, error) {
	var message queuedMessage
	err := database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Raw(`
			SELECT q.messageid AS id, COALESCE(NULLIF(d.oldnumber, ''), d.number, '') AS number,
			       m.messagetype AS message_type, m.payload, q.attempts
			FROM hmdm_android_mqtt_queue q
			JOIN pushmessages m ON m.id = q.messageid
			JOIN pendingpushes p ON p.messageid = m.id
			JOIN devices d ON d.id = m.deviceid
			WHERE q.next_attempt <= ? AND p.createtime > ?
			ORDER BY q.next_attempt, q.messageid
			LIMIT 1 FOR UPDATE OF q SKIP LOCKED
		`, now, now.Add(-expiredPendingAge).UnixMilli()).Scan(&message)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}

		err := publish(message.Number, message.MessageType, message.Payload)
		if err == nil || errors.Is(err, errInvalidMessage) {
			if err != nil {
				log.Print("[android-mqtt] invalid message kept for HTTP polling")
			}
			return tx.Exec("DELETE FROM hmdm_android_mqtt_queue WHERE messageid = ?", message.ID).Error
		}
		delay := time.Second << min(message.Attempts, 6)
		log.Print("[android-mqtt] publish failed, retry scheduled")
		return tx.Exec(`UPDATE hmdm_android_mqtt_queue SET attempts = attempts + 1,
			next_attempt = ? WHERE messageid = ?`, now.Add(delay), message.ID).Error
	})
	return message.ID != 0, err
}

func runMQTT(ctx context.Context, database *gorm.DB, broker *MQTT) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Limit each pass so a large broadcast yields between batches.
			for i := 0; i < 50 && ctx.Err() == nil && broker.Connected(); i++ {
				worked, err := processMQTT(ctx, database, time.Now(), broker.Publish)
				if err != nil {
					log.Printf("[android-mqtt] process queue: %v", err)
				}
				if err != nil || !worked {
					break
				}
			}
		}
	}
}
