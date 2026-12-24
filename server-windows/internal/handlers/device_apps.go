package handlers

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// AssignDeviceApp assigns one catalog app directly to a device.
func (h *WindowsHandler) AssignDeviceApp(c *gin.Context) {
	hardwareID := stringsTrimHardwareID(c)
	if hardwareID == "" {
		return
	}

	appID, ok := parseUintParam(c.Param("appId"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid app id"})
		return
	}

	var device models.WindowsDevice
	if err := db.DB.Where("hardware_id = ?", hardwareID).First(&device).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to lookup device"})
		return
	}

	if err := db.DB.First(&models.Application{}, appID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "application not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to lookup application"})
		return
	}

	var req models.AssignDeviceAppRequest
	_ = c.ShouldBindJSON(&req)

	var link models.WindowsDeviceApp
	lookupErr := db.DB.Where("device_id = ? AND app_id = ?", device.ID, appID).First(&link).Error
	created := false
	switch {
	case errors.Is(lookupErr, gorm.ErrRecordNotFound):
		link = models.WindowsDeviceApp{DeviceID: device.ID, AppID: appID, VersionID: req.VersionID}
		if err := db.DB.Create(&link).Error; err != nil {
			log.Printf("[assign-device-app] save failed: device_id=%d app_id=%d err=%v", device.ID, appID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to assign app to device"})
			return
		}
		created = true
	case lookupErr != nil:
		log.Printf("[assign-device-app] lookup failed: device_id=%d app_id=%d err=%v", device.ID, appID, lookupErr)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to assign app to device"})
		return
	default:
		link.VersionID = req.VersionID
		if err := db.DB.Save(&link).Error; err != nil {
			log.Printf("[assign-device-app] update failed: device_id=%d app_id=%d err=%v", device.ID, appID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to assign app to device"})
			return
		}
	}

	if err := upsertDeviceAppStatusPending(device.ID, appID); err != nil {
		log.Printf("[assign-device-app] status init failed: device_id=%d app_id=%d err=%v", device.ID, appID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to initialize app deployment status"})
		return
	}

	statusCode := http.StatusOK
	if created {
		statusCode = http.StatusCreated
	}

	log.Printf("[assign-device-app] device_id=%d app_id=%d hardware_id=%q", device.ID, appID, hardwareID)
	c.Status(statusCode)
}

// UnassignDeviceApp removes a direct app assignment from a device.
func (h *WindowsHandler) UnassignDeviceApp(c *gin.Context) {
	hardwareID := stringsTrimHardwareID(c)
	if hardwareID == "" {
		return
	}

	appID, ok := parseUintParam(c.Param("appId"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid app id"})
		return
	}

	var device models.WindowsDevice
	if err := db.DB.Where("hardware_id = ?", hardwareID).First(&device).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to lookup device"})
		return
	}

	result := db.DB.Where("device_id = ? AND app_id = ?", device.ID, appID).Delete(&models.WindowsDeviceApp{})
	if result.Error != nil {
		log.Printf("[unassign-device-app] delete failed: device_id=%d app_id=%d err=%v", device.ID, appID, result.Error)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to unassign app from device"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "direct app assignment not found"})
		return
	}

	if err := db.DB.Where("device_id = ? AND app_id = ?", device.ID, appID).Delete(&models.DeviceAppStatus{}).Error; err != nil {
		log.Printf("[unassign-device-app] status cleanup failed: device_id=%d app_id=%d err=%v", device.ID, appID, err)
	}

	log.Printf("[unassign-device-app] device_id=%d app_id=%d hardware_id=%q", device.ID, appID, hardwareID)
	c.Status(http.StatusNoContent)
}

// RetryDeviceApp resets a failed app deployment so the agent can install it again.
func (h *WindowsHandler) RetryDeviceApp(c *gin.Context) {
	hardwareID := stringsTrimHardwareID(c)
	if hardwareID == "" {
		return
	}

	appID, ok := parseUintParam(c.Param("appId"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid app id"})
		return
	}

	var device models.WindowsDevice
	if err := db.DB.Where("hardware_id = ?", hardwareID).First(&device).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to lookup device"})
		return
	}

	var status models.DeviceAppStatus
	err := db.DB.Where("device_id = ? AND app_id = ?", device.ID, appID).First(&status).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "app deployment status not found"})
		return
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to lookup app deployment status"})
		return
	case status.Status != models.AppStatusFailed:
		c.JSON(http.StatusBadRequest, gin.H{"error": "only failed app deployments can be retried"})
		return
	}

	if err := upsertDeviceAppStatusPending(device.ID, appID); err != nil {
		log.Printf("[retry-device-app] status reset failed: device_id=%d app_id=%d err=%v", device.ID, appID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to reset app deployment status"})
		return
	}

	log.Printf("[retry-device-app] device_id=%d app_id=%d hardware_id=%q", device.ID, appID, hardwareID)
	c.Status(http.StatusNoContent)
}

func upsertDeviceAppStatusPending(deviceID, appID uint) error {
	return upsertDeviceAppStatus(deviceID, appID, models.AppStatusPending, "", nil)
}

const appDeploymentStaleAfter = 2 * time.Hour

var staleAppDeploymentStatuses = []string{
	models.AppStatusPending,
	models.AppStatusDownloading,
	models.AppStatusInstalling,
}

func expireStaleAppDeployments(deviceID uint) error {
	cutoff := time.Now().Add(-appDeploymentStaleAfter)
	result := db.DB.Model(&models.DeviceAppStatus{}).
		Where("device_id = ? AND status IN ? AND updated_at < ?", deviceID, staleAppDeploymentStatuses, cutoff).
		Updates(map[string]interface{}{
			"status":        models.AppStatusTimeout,
			"error_message": models.AppDeploymentTimeoutMessage,
			"updated_at":    time.Now(),
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected > 0 {
		log.Printf("[app-deployments] marked %d stale deployment(s) as timeout for device_id=%d", result.RowsAffected, deviceID)
	}
	return nil
}

func upsertDeviceAppStatus(deviceID, appID uint, status, errorMessage string, attemptedCatalogUpdatedAt *time.Time) error {
	now := time.Now()
	record := models.DeviceAppStatus{
		DeviceID:                  deviceID,
		AppID:                     appID,
		Status:                    status,
		ErrorMessage:              strings.TrimSpace(errorMessage),
		AttemptedCatalogUpdatedAt: attemptedCatalogUpdatedAt,
		UpdatedAt:                 now,
	}

	columns := []string{"status", "error_message", "updated_at"}
	if attemptedCatalogUpdatedAt != nil {
		columns = append(columns, "attempted_catalog_updated_at")
	}
	conflict := clause.OnConflict{
		Columns:   []clause.Column{{Name: "device_id"}, {Name: "app_id"}},
		DoUpdates: clause.AssignmentColumns(columns),
	}
	// Older agents can send a late cancellation after a successful batch.
	// Check the persisted result atomically, including concurrent callbacks.
	if status == models.AppStatusCanceled {
		conflict.Where = clause.Where{Exprs: []clause.Expression{
			gorm.Expr("device_app_statuses.status NOT IN (?, ?)", models.AppStatusSuccess, models.AppStatusSkipped),
		}}
	}
	return db.DB.Clauses(conflict).Create(&record).Error
}

func catalogUpdatedAtForDeviceApp(device models.WindowsDevice, appID uint) *time.Time {
	requiredApps, err := loadMergedRequiredApps(device)
	if err != nil {
		return nil
	}
	for _, app := range requiredApps {
		if app.ID == appID {
			updatedAt := app.UpdatedAt.UTC()
			return &updatedAt
		}
	}

	version, _, err := resolveApplicationVersion(appID, nil)
	if err != nil {
		return nil
	}
	requiredApp := applicationVersionToRequiredApp(models.Application{ID: appID}, version)
	updatedAt := requiredApp.UpdatedAt.UTC()
	return &updatedAt
}

func syncDirectAppStatusFromInstallLog(hardwareID string, appID uint, installStatus, output string) {
	var device models.WindowsDevice
	if err := db.DB.Where("hardware_id = ?", hardwareID).First(&device).Error; err != nil {
		log.Printf("[app-install-log] direct status sync skipped: device lookup failed hardware_id=%q err=%v", hardwareID, err)
		return
	}

	var link models.WindowsDeviceApp
	if err := db.DB.Where("device_id = ? AND app_id = ?", device.ID, appID).First(&link).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return
		}
		log.Printf("[app-install-log] direct status sync skipped: assignment lookup failed device_id=%d app_id=%d err=%v", device.ID, appID, err)
		return
	}

	appStatus := models.AppStatusSuccess
	errorMessage := ""
	if installStatus == models.AppInstallStatusFailed {
		appStatus = models.AppStatusFailed
		errorMessage = output
	}

	if err := upsertDeviceAppStatus(device.ID, appID, appStatus, errorMessage, catalogUpdatedAtForDeviceApp(device, appID)); err != nil {
		log.Printf("[app-install-log] direct status sync failed: device_id=%d app_id=%d status=%q err=%v", device.ID, appID, appStatus, err)
		return
	}

	log.Printf("[app-install-log] synced direct app status device_id=%d app_id=%d status=%q", device.ID, appID, appStatus)
}

func deleteDirectDeviceApps(deviceID uint) error {
	return db.DB.Where("device_id = ?", deviceID).Delete(&models.WindowsDeviceApp{}).Error
}
