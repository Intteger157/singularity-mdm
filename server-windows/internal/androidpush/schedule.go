package androidpush

import (
	"context"
	"log"
	"time"

	"gorm.io/gorm"
)

func runSchedules(ctx context.Context, database *gorm.DB, location *time.Location, mqttPending bool) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	var lastMinute time.Time
	for {
		minute := time.Now().Truncate(time.Minute)
		if !minute.Equal(lastMinute) {
			if err := enqueueScheduled(ctx, database, minute.In(location), mqttPending); err != nil {
				log.Printf("[android-schedule] enqueue notifications: %v", err)
			} else {
				lastMinute = minute
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func enqueueScheduled(ctx context.Context, database *gorm.DB, minute time.Time, mqttPending bool) error {
	// Legacy masks are zero-indexed bit strings, with Sunday in the first position.
	// The unique run key and all inserts share one statement and commit.
	return database.WithContext(ctx).Exec(`
		WITH claimed AS (
			INSERT INTO hmdm_android_push_runs (schedule_id, scheduled_at)
			SELECT id, ? FROM plugin_push_schedule
			WHERE get_bit(minbit, ?) = 1 AND get_bit(hourbit, ?) = 1
				AND get_bit(daybit, ?) = 1 AND get_bit(weekdaybit, ?) = 1 AND get_bit(monthbit, ?) = 1
				AND char_length(messagetype) BETWEEN 1 AND 50
				AND scope IN ('all', 'device', 'group', 'configuration')
			ORDER BY id
			ON CONFLICT DO NOTHING
			RETURNING schedule_id
		), history AS (
			INSERT INTO plugin_push_messages (customerid, deviceid, ts, messagetype, payload)
			SELECT d.customerid, d.id, ?, s.messagetype,
			       CASE WHEN btrim(s.payload) <> '' THEN s.payload END
			FROM claimed
			JOIN plugin_push_schedule s ON s.id = claimed.schedule_id
			JOIN devices d ON d.customerid = s.customerid
			WHERE s.scope = 'all'
				OR (s.scope = 'device' AND d.id = s.deviceid)
				OR (s.scope = 'configuration' AND d.configurationid = s.configurationid)
				OR (s.scope = 'group' AND EXISTS (
					SELECT 1 FROM devicegroups dg
					JOIN groups g ON g.id = dg.groupid AND g.customerid = s.customerid
					WHERE dg.deviceid = d.id AND g.id = s.groupid
				))
			RETURNING deviceid, messagetype, payload
		), messages AS (
			INSERT INTO pushmessages (deviceid, messagetype, payload)
			SELECT deviceid, messagetype, payload FROM history RETURNING id
		), polling AS (
			INSERT INTO pendingpushes (messageid, status, createtime)
			SELECT id, 0, ? FROM messages RETURNING messageid
		)
		INSERT INTO hmdm_android_mqtt_queue (messageid)
		SELECT messageid FROM polling WHERE ?
	`, minute, minute.Minute(), minute.Hour(), minute.Day()-1, int(minute.Weekday()), int(minute.Month())-1,
		minute.UnixMilli(), minute.UnixMilli(), mqttPending).Error
}
