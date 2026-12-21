package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// StartAndroidStatusRefresh prepares and starts the standalone configuration event worker.
func StartAndroidStatusRefresh(ctx context.Context, database *gorm.DB) error {
	if err := prepareAndroidStatusRefresh(database.WithContext(ctx)); err != nil {
		return err
	}
	go runAndroidStatusRefresh(ctx, database.Session(&gorm.Session{Logger: logger.Discard}))
	return nil
}

func prepareAndroidStatusRefresh(database *gorm.DB) error {
	return database.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(2082003, hashtext(current_schema()))").Error; err != nil {
			return err
		}
		return tx.Exec(`
			CREATE TABLE IF NOT EXISTS hmdm_android_status_refresh (
				deviceid integer PRIMARY KEY REFERENCES devices(id) ON DELETE CASCADE,
				next_attempt timestamptz NOT NULL DEFAULT now()
			);
			CREATE INDEX IF NOT EXISTS hmdm_android_status_refresh_next_idx
				ON hmdm_android_status_refresh (next_attempt, deviceid);
		`).Error
	})
}

func queueAndroidStatusForDevices(tx *gorm.DB, ids []int) error {
	if len(ids) == 0 {
		return nil
	}
	return queueAndroidStatus(tx, tx.Table("devices").Select("id").Where("id IN (?)", ids))
}

func queueAndroidStatusForConfigurations(tx *gorm.DB, ids []int) error {
	if len(ids) == 0 {
		return nil
	}
	return queueAndroidStatus(tx, tx.Table("devices").Select("id").Where("configurationid IN (?)", ids))
}

func queueAndroidStatusForApplication(tx *gorm.DB, appID int) error {
	configurations := tx.Table("configurationapplications").Select("configurationid").Where("applicationid = ?", appID)
	return queueAndroidStatus(tx, tx.Table("devices").Select("id").Where("configurationid IN (?)", configurations))
}

func queueAndroidStatusForFile(tx *gorm.DB, fileID int) error {
	configurations := tx.Table("configurationfiles").Select("configurationid").Where("fileid = ?", fileID)
	return queueAndroidStatus(tx, tx.Table("devices").Select("id").Where("configurationid IN (?)", configurations))
}

func queueAndroidStatus(tx *gorm.DB, devices *gorm.DB) error {
	if os.Getenv("GO_MDM_STANDALONE") != "true" {
		return nil
	}
	// Conflict with an in-flight job waits for it to commit. A newer mutation
	// then leaves fresh work even if that job already read the old configuration.
	return tx.Exec(`INSERT INTO hmdm_android_status_refresh (deviceid)
		SELECT id FROM (?) AS target ORDER BY id
		ON CONFLICT (deviceid) DO UPDATE SET next_attempt = EXCLUDED.next_attempt`, devices).Error
}

func runAndroidStatusRefresh(ctx context.Context, database *gorm.DB) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for i := 0; i < 50 && ctx.Err() == nil; i++ {
				worked, err := refreshQueuedAndroidStatus(ctx, database)
				if err != nil {
					log.Printf("[android-status-refresh] process queue failed (%T)", err)
				}
				if err != nil || !worked {
					break
				}
			}
		}
	}
}

func refreshQueuedAndroidStatus(ctx context.Context, database *gorm.DB) (bool, error) {
	var device androidSyncDevice
	err := database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Avoid blocking an inventory write that holds the device row and may
		// race a producer inserting or refreshing this queue entry.
		result := tx.Raw(`SELECT d.id, d.configurationid, d.info
			FROM hmdm_android_status_refresh AS q JOIN devices AS d ON d.id = q.deviceid
			WHERE q.next_attempt <= now() ORDER BY q.next_attempt, q.deviceid
			LIMIT 1 FOR NO KEY UPDATE OF d SKIP LOCKED FOR UPDATE OF q SKIP LOCKED`).Scan(&device)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		err := tx.Transaction(func(savepoint *gorm.DB) error {
			return refreshAndroidStatusFromInventory(savepoint, device)
		})
		if err != nil && !errors.Is(err, errAndroidStatusInventory) {
			log.Printf("[android-status-refresh] device %d will be retried (%T)", device.ID, err)
			return tx.Exec(`UPDATE hmdm_android_status_refresh SET next_attempt = now() + interval '30 seconds'
				WHERE deviceid = ?`, device.ID).Error
		}
		if errors.Is(err, errAndroidStatusInventory) {
			log.Printf("[android-status-refresh] invalid stored inventory for device %d", device.ID)
		}
		return tx.Exec("DELETE FROM hmdm_android_status_refresh WHERE deviceid = ?", device.ID).Error
	})
	return device.ID != 0, err
}

func refreshAndroidStatusFromInventory(tx *gorm.DB, device androidSyncDevice) error {
	if device.Info == nil || strings.TrimSpace(*device.Info) == "" {
		return writeAndroidSyncStatuses(tx, device.ID, "OTHER", "FAILURE")
	}
	// Parse just the fields needed for status. Unrelated legacy telemetry may
	// contain fields or types unknown to the current launcher schema.
	snapshot := struct {
		Applications *[]*androidSyncApp  `json:"applications"`
		Files        *[]*androidSyncFile `json:"files"`
	}{Applications: &[]*androidSyncApp{}, Files: &[]*androidSyncFile{}}
	if err := json.Unmarshal([]byte(*device.Info), &snapshot); err != nil {
		return errAndroidStatusInventory
	}
	return saveAndroidSyncStatuses(tx, device, &androidSyncInfo{Applications: snapshot.Applications, Files: snapshot.Files})
}
