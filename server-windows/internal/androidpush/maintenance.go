package androidpush

import (
	"context"
	"fmt"
	"log"
	"time"

	"gorm.io/gorm"
)

// StartMaintenance starts the Go executor after the legacy schema is available.
func StartMaintenance(ctx context.Context, database *gorm.DB, broker *MQTT, location *time.Location) error {
	scheduled, err := prepareMaintenance(ctx, database)
	if err != nil {
		return err
	}
	if scheduled {
		go runSchedules(ctx, database, location, broker != nil)
	}
	if broker != nil {
		go runMQTT(ctx, database, broker)
	}
	go runRetention(ctx, database, scheduled)
	return nil
}

func prepareMaintenance(ctx context.Context, database *gorm.DB) (bool, error) {
	var scheduled bool
	err := database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(2082002, hashtext(current_schema()))").Error; err != nil {
			return err
		}
		if err := tx.Exec(`
			CREATE TABLE IF NOT EXISTS hmdm_android_mqtt_queue (
				messageid integer PRIMARY KEY REFERENCES pushmessages(id) ON DELETE CASCADE,
				attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
				next_attempt timestamptz NOT NULL DEFAULT now()
			);
			CREATE INDEX IF NOT EXISTS hmdm_android_mqtt_next_attempt_idx ON hmdm_android_mqtt_queue (next_attempt, messageid);
		`).Error; err != nil {
			return err
		}
		scheduled = tx.Migrator().HasTable("plugin_push_schedule")
		if !scheduled {
			return nil
		}
		return tx.Exec(`
			CREATE TABLE IF NOT EXISTS hmdm_android_push_runs (
				schedule_id integer NOT NULL REFERENCES plugin_push_schedule(id) ON DELETE CASCADE,
				scheduled_at timestamptz NOT NULL,
				PRIMARY KEY (schedule_id, scheduled_at)
			);
			CREATE INDEX IF NOT EXISTS hmdm_android_push_runs_time_idx ON hmdm_android_push_runs (scheduled_at);
		`).Error
	})
	return scheduled, err
}

func runRetention(ctx context.Context, database *gorm.DB, scheduled bool) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	var nextHistory time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if err := purgeNotifications(ctx, database, now); err != nil {
				log.Printf("[android-retention] notification purge: %v", err)
			}
			if !now.Before(nextHistory) {
				if err := purgeHistory(ctx, database, now, scheduled); err != nil {
					log.Printf("[android-retention] history purge: %v", err)
				} else {
					nextHistory = now.Add(24 * time.Hour)
				}
			}
		}
	}
}

func purgeNotifications(ctx context.Context, database *gorm.DB, now time.Time) error {
	return runRetentionJob(ctx, database, 1, func(tx *gorm.DB) error {
		return tx.Exec(`
			DELETE FROM pushmessages m USING pendingpushes p
			WHERE p.messageid = m.id AND
				((p.status = 0 AND p.createtime <= ?) OR (p.status = 1 AND p.sendtime <= ?))
		`, now.Add(-expiredPendingAge).UnixMilli(), now.Add(-deliveredAge).UnixMilli()).Error
	})
}

func purgeHistory(ctx context.Context, database *gorm.DB, now time.Time, scheduled bool) error {
	return runRetentionJob(ctx, database, 2, func(tx *gorm.DB) error {
		if tx.Migrator().HasTable("plugin_deviceinfo_deviceparams") && tx.Migrator().HasTable("plugin_deviceinfo_settings") {
			if err := tx.Exec(`
				DELETE FROM plugin_deviceinfo_deviceparams d USING plugin_deviceinfo_settings s
				WHERE s.customerid = d.customerid
					AND d.ts < EXTRACT(EPOCH FROM date_trunc('day', CAST(? AS timestamptz) - s.datapreserveperiod * interval '1 day')) * 1000
			`, now).Error; err != nil {
				return fmt.Errorf("device info: %w", err)
			}
		}
		if tx.Migrator().HasTable("plugin_devicelog_log") && tx.Migrator().HasTable("plugin_devicelog_settings") {
			if err := tx.Exec(`
				DELETE FROM plugin_devicelog_log d USING plugin_devicelog_settings s
				WHERE s.customerid = d.customerid
					AND d.createtime < EXTRACT(EPOCH FROM date_trunc('day', CAST(? AS timestamptz) - s.logspreserveperiod * interval '1 day')) * 1000
			`, now).Error; err != nil {
				return fmt.Errorf("device log: %w", err)
			}
		}
		if tx.Migrator().HasTable("plugin_devicelocation_history") {
			if err := tx.Exec("DELETE FROM plugin_devicelocation_history WHERE ts < ?", now.Add(-90*24*time.Hour).UnixMilli()).Error; err != nil {
				return fmt.Errorf("device location: %w", err)
			}
		}
		if scheduled {
			return tx.Exec("DELETE FROM hmdm_android_push_runs WHERE scheduled_at < ?", now.Add(-deliveredAge)).Error
		}
		return nil
	})
}

func runRetentionJob(ctx context.Context, database *gorm.DB, jobID int, run func(*gorm.DB) error) error {
	return database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var locked bool
		if err := tx.Raw("SELECT pg_try_advisory_xact_lock(2082010 + ?, hashtext(current_schema()))", jobID).Scan(&locked).Error; err != nil || !locked {
			return err
		}
		return run(tx)
	})
}
