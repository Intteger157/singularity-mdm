package handlers

import (
	"log"

	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/models"
)

// The same precedence as the effective configuration, across the fleet.
// Excluding one profile lets cleanup see which devices still require the app.
const effectiveAppAssignments = `SELECT DISTINCT ON (device_id) device_id, version_id
FROM (
	SELECT device_id, version_id, 3 AS priority, 0 AS profile_id
	FROM windows_device_apps WHERE app_id = @app
	UNION ALL
	SELECT d.device_id, a.version_id, 2, a.profile_id
	FROM profile_apps a JOIN windows_config_profiles p ON p.id = a.profile_id AND p.is_active
	JOIN windows_profile_devices d ON d.profile_id = p.id
	WHERE a.app_id = @app AND p.id <> @exclude
	UNION ALL
	SELECT d.id, a.version_id, 1, a.profile_id
	FROM profile_apps a JOIN windows_config_profiles p ON p.id = a.profile_id AND p.is_active
	JOIN windows_profile_groups g ON g.profile_id = p.id
	JOIN windows_devices d ON d.group_id = g.group_id
	WHERE a.app_id = @app AND p.id <> @exclude
) assignments ORDER BY device_id, priority DESC, profile_id DESC`

func requeueLatestAppVersionDeployments(appID uint, version models.ApplicationVersion) error {
	return requeueAppVersionDeployments(appID, version)
}

func requeueAppVersionDeployments(appID uint, version models.ApplicationVersion) error {
	deviceIDs, err := listDevicesWithAppVersionAssignment(appID, version.ID)
	if err != nil {
		return err
	}
	if len(deviceIDs) == 0 {
		return nil
	}

	catalogTime := version.UpdatedAt.UTC()
	if catalogTime.IsZero() {
		catalogTime = version.UploadedAt.UTC()
	}

	// A new catalog revision must reach every device, including the ones that
	// previously failed, timed out or were canceled: those statuses are terminal
	// and would otherwise keep the app out of the effective configuration.
	var statuses []models.DeviceAppStatus
	if err := db.DB.Where(
		"device_id IN ? AND app_id = ? AND status IN ?",
		deviceIDs,
		appID,
		[]string{
			models.AppStatusSuccess,
			models.AppStatusSkipped,
			models.AppStatusFailed,
			models.AppStatusTimeout,
			models.AppStatusCanceled,
		},
	).Find(&statuses).Error; err != nil {
		return err
	}

	requeued := 0
	for _, status := range statuses {
		if status.AttemptedCatalogUpdatedAt != nil && !catalogTime.After(status.AttemptedCatalogUpdatedAt.UTC()) {
			continue
		}
		if err := upsertDeviceAppStatus(status.DeviceID, appID, models.AppStatusPending, "", nil); err != nil {
			return err
		}
		requeued++
	}

	if requeued > 0 {
		log.Printf(
			"[requeue-app-version] app_id=%d version_id=%d version=%q requeued_devices=%d",
			appID,
			version.ID,
			version.Version,
			requeued,
		)
	}
	return nil
}

func listDevicesWithAppVersionAssignment(appID, versionID uint) ([]uint, error) {
	latest, err := latestActiveApplicationVersion(appID)
	if err != nil {
		return nil, err
	}
	var ids []uint
	err = db.DB.Raw("SELECT device_id FROM ("+effectiveAppAssignments+") effective WHERE COALESCE(version_id, @latest) = @version",
		map[string]any{"app": appID, "exclude": 0, "latest": latest.ID, "version": versionID}).Scan(&ids).Error
	return ids, err
}
