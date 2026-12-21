package handlers

import (
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/auth"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/middleware"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// WindowsHandler serves REST endpoints for the Windows MDM agent.
type WindowsHandler struct {
	jwtSecret         string
	terminalRelay     *terminalRelay
	taskManagerRelay  *taskManagerRelay
	fileExplorerRelay *fileExplorerRelay
	clientIP          middleware.LegacyClientIP
}

// NewWindowsHandler creates a Windows agent API handler.
func NewWindowsHandler() *WindowsHandler {
	return &WindowsHandler{
		jwtSecret:         strings.TrimSpace(os.Getenv("JWT_SECRET")),
		terminalRelay:     newTerminalRelay(),
		taskManagerRelay:  newTaskManagerRelay(),
		fileExplorerRelay: newFileExplorerRelay(),
		clientIP:          middleware.NewLegacyClientIP(os.Getenv("GO_LEGACY_TRUSTED_PROXIES"), os.Getenv("GO_LEGACY_CLIENT_IP_HEADER")),
	}
}

// Enroll accepts an enrollment token and hardware ID, returning a per-device secret.
func (h *WindowsHandler) Enroll(c *gin.Context) {
	var req models.EnrollRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid enrollment request"})
		return
	}
	req.HardwareID = strings.TrimSpace(req.HardwareID)
	req.EnrollmentToken = strings.TrimSpace(req.EnrollmentToken)
	if req.HardwareID == "" || len(req.HardwareID) > 256 || req.EnrollmentToken == "" || len(req.EnrollmentToken) > 256 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid enrollment request"})
		return
	}
	if db.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
		return
	}
	rawToken, hash, err := auth.GenerateAgentToken()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to issue agent token"})
		return
	}

	if strings.HasPrefix(req.EnrollmentToken, agentRecoveryPrefix) {
		h.recoverAgent(c, req, rawToken, hash)
		return
	}

	device := models.WindowsDevice{HardwareID: req.HardwareID, AgentTokenHash: hash}
	if err := applyDefaultGroupToNewDevice(&device); err != nil {
		log.Printf("[enroll] default group lookup failed: %v", err)
	}
	markDeviceAgentActive(&device)

	err = db.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := consumeEnrollmentToken(tx, req.EnrollmentToken, req.HardwareID, time.Now().UTC()); err != nil {
			return err
		}
		result := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "hardware_id"}}, DoNothing: true}).Create(&device)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errDeviceAlreadyEnrolled
		}
		return nil
	})
	switch {
	case errors.Is(err, errEnrollmentTokenInvalid):
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired enrollment token"})
		return
	case errors.Is(err, errDeviceAlreadyEnrolled):
		c.JSON(http.StatusConflict, gin.H{"error": "device already enrolled"})
		return
	case err != nil:
		log.Printf("[enroll] transaction failed: hardware_id=%q", req.HardwareID)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to enroll device"})
		return
	}
	if err := assignDefaultProfileToDevice(device.ID); err != nil {
		log.Printf("[enroll] default profile assignment failed: device_id=%d err=%v", device.ID, err)
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, models.EnrollResponse{AuthToken: rawToken})
}

// Checkin records lightweight agent presence without a full inventory upload.
func (h *WindowsHandler) Checkin(c *gin.Context) {
	device, ok := middleware.ValidatedDevice(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "device not authenticated"})
		return
	}

	var req models.CheckinRequest
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}

	if version := strings.TrimSpace(req.AgentVersion); version != "" && version != device.AgentVersion {
		device.AgentVersion = version
	}

	device.LastCheckin = time.Now()
	markDeviceAgentActive(&device)
	if err := db.DB.Omit("AgentTokenHash").Save(&device).Error; err != nil {
		log.Printf("[checkin] save failed: hardware_id=%q err=%v", device.HardwareID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update device checkin"})
		return
	}

	effective, err := buildEffectiveConfig(device)
	if err != nil {
		log.Printf("[checkin] effective config failed: hardware_id=%q err=%v", device.HardwareID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to build effective configuration"})
		return
	}

	configHash := models.EffectiveConfigHash(effective)
	clientHash := strings.TrimSpace(c.GetHeader("X-Config-Hash"))
	configChanged := clientHash == "" || clientHash != configHash

	c.JSON(http.StatusOK, models.CheckinResponse{
		ConfigHash:    configHash,
		ConfigChanged: configChanged,
	})
}

// Inventory accepts authenticated inventory uploads from enrolled agents.
func (h *WindowsHandler) Inventory(c *gin.Context) {
	deviceID := strings.TrimSpace(c.GetHeader("X-Device-Id"))
	if deviceID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing X-Device-Id header"})
		return
	}

	var req models.InventoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var device models.WindowsDevice
	if err := db.DB.Where("hardware_id = ?", deviceID).First(&device).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
			return
		}

		log.Printf("[inventory] lookup failed: hardware_id=%q err=%v", deviceID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to lookup device"})
		return
	}

	device.Hostname = req.Hostname
	device.OSVersion = req.OSVersion
	device.CPU = req.CPU
	device.CPUCores = req.CPUCores
	device.CPUThreads = req.CPUThreads
	device.CPUFrequencyGHz = req.CPUFrequencyGHz
	device.RAM_GB = req.RAM_GB
	device.DiskTotal_GB = req.DiskTotal_GB
	device.DiskUsed_GB = req.DiskUsed_GB
	device.Manufacturer = req.Manufacturer
	device.Model = req.Model
	if sanitized := models.SanitizeSerialNumber(req.SerialNumber); sanitized != "" {
		device.SerialNumber = sanitized
	} else if strings.TrimSpace(req.SerialNumber) != "" {
		device.SerialNumber = ""
	} else if models.SanitizeSerialNumber(device.SerialNumber) == "" && strings.TrimSpace(device.SerialNumber) != "" {
		device.SerialNumber = ""
	}
	device.CurrentUser = req.CurrentUser
	device.UptimeSeconds = req.UptimeSeconds
	device.AntivirusName = req.AntivirusName
	device.AntivirusActive = req.AntivirusActive
	device.AntivirusDefinitionsUpdated = req.AntivirusDefinitionsUpdated
	device.Latitude = req.Latitude
	device.Longitude = req.Longitude
	device.LocalIP = req.LocalIP
	if address := h.clientIP.Resolve(c.Request); address.IsValid() {
		device.PublicIP = address.String()
	}
	device.WifiBSSID = req.WifiBSSID
	device.PendingUpdates = req.PendingUpdates
	device.LastUpdateCheck = req.LastUpdateCheck
	if key := strings.TrimSpace(req.BitLockerKey); key != "" {
		ciphertext, err := sealBitLockerRecovery(device.HardwareID, key)
		if err != nil {
			log.Printf("[inventory] BitLocker escrow unavailable: hardware_id=%q", device.HardwareID)
		} else {
			device.BitLockerKey = ciphertext
		}
	}
	device.BatteryLevel = req.BatteryLevel
	device.BatteryStatus = req.BatteryStatus
	device.DiskEncrypted = req.DiskEncrypted
	device.EncryptionStatus = req.EncryptionStatus
	device.LastCheckin = time.Now()
	markDeviceAgentActive(&device)

	if disks, err := models.EncodeDisks(req.Disks); err != nil {
		log.Printf("[inventory] encode disks failed: hardware_id=%q err=%v", deviceID, err)
	} else {
		device.Disks = disks
	}

	if localUsers, err := models.EncodeLocalUsers(req.LocalUsers); err != nil {
		log.Printf("[inventory] encode local users failed: hardware_id=%q err=%v", deviceID, err)
	} else {
		device.LocalUsers = localUsers
	}

	if installedSoftware, err := models.EncodeInstalledSoftware(req.InstalledSoftware); err != nil {
		log.Printf("[inventory] encode installed software failed: hardware_id=%q err=%v", deviceID, err)
	} else {
		device.InstalledSoftware = installedSoftware
	}

	if pendingUpdates, err := models.EncodeWindowsUpdates(req.PendingUpdatesList); err != nil {
		log.Printf("[inventory] encode pending updates failed: hardware_id=%q err=%v", deviceID, err)
	} else {
		device.PendingUpdatesList = pendingUpdates
	}

	if installedUpdates, err := models.EncodeWindowsUpdates(req.InstalledUpdatesList); err != nil {
		log.Printf("[inventory] encode installed updates failed: hardware_id=%q err=%v", deviceID, err)
	} else {
		device.InstalledUpdatesList = installedUpdates
	}

	if err := db.DB.Omit("AgentTokenHash").Save(&device).Error; err != nil {
		log.Printf("[inventory] save failed: hardware_id=%q err=%v", deviceID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update device"})
		return
	}

	log.Printf(
		"[inventory] updated device_id=%q hostname=%q os=%q cpu=%q ram_gb=%d disk=%d/%d gb",
		deviceID,
		req.Hostname,
		req.OSVersion,
		req.CPU,
		req.RAM_GB,
		req.DiskUsed_GB,
		req.DiskTotal_GB,
	)

	c.JSON(http.StatusOK, models.InventorySyncResponse{
		Commands: pendingDeviceCommands(deviceID),
	})
}

// Uninstall marks a device as having removed the Windows agent.
func (h *WindowsHandler) Uninstall(c *gin.Context) {
	deviceID, ok := agentDeviceIDFromRequest(c)
	if !ok {
		return
	}

	var device models.WindowsDevice
	if err := db.DB.Where("hardware_id = ?", deviceID).First(&device).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
			return
		}

		log.Printf("[uninstall] lookup failed: hardware_id=%q err=%v", deviceID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to lookup device"})
		return
	}

	now := time.Now().UTC()
	device.AgentStatus = models.AgentStatusUninstalled
	device.UninstalledAt = &now

	if err := db.DB.Omit("AgentTokenHash").Save(&device).Error; err != nil {
		log.Printf("[uninstall] save failed: hardware_id=%q err=%v", deviceID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to mark device uninstalled"})
		return
	}

	log.Printf("[uninstall] agent removed hardware_id=%q hostname=%q", deviceID, device.Hostname)
	c.Status(http.StatusOK)
}

func agentDeviceIDFromRequest(c *gin.Context) (string, bool) {
	deviceID := strings.TrimSpace(c.GetHeader("X-Device-Id"))
	if deviceID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing X-Device-Id header"})
		return "", false
	}

	return deviceID, true
}

func markDeviceAgentActive(device *models.WindowsDevice) {
	device.AgentStatus = models.AgentStatusActive
	device.UninstalledAt = nil
}

// ListDevices returns paginated Windows agents from the windows_devices table.
func (h *WindowsHandler) ListDevices(c *gin.Context) {
	pageNum := parsePositiveInt(c.DefaultQuery("pageNum", "1"), 1)
	pageSize := parsePositiveInt(c.DefaultQuery("pageSize", "50"), 50)
	if pageSize > 200 {
		pageSize = 200
	}

	searchValue := strings.TrimSpace(c.Query("value"))
	sortBy := strings.TrimSpace(c.DefaultQuery("sortBy", "HOSTNAME"))
	sortDir := strings.TrimSpace(c.DefaultQuery("sortDir", "ASC"))
	query := db.DB.Model(&models.WindowsDevice{})
	query = applyWindowsDeviceSearch(query, searchValue)

	var totalItemsCount int64
	if err := query.Count(&totalItemsCount).Error; err != nil {
		log.Printf("[list-devices] count failed: err=%v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to count devices"})
		return
	}

	offset := (pageNum - 1) * pageSize
	var devices []models.WindowsDevice
	if err := query.Order(windowsDeviceSortExpr(sortBy, sortDir)).
		Offset(offset).
		Limit(pageSize).
		Find(&devices).Error; err != nil {
		log.Printf("[list-devices] query failed: err=%v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list devices"})
		return
	}

	items := enrichDeviceJSONList(devices)

	c.JSON(http.StatusOK, models.WindowsDeviceListResponse{
		Items:           items,
		TotalItemsCount: totalItemsCount,
	})
}

// GetDevice returns a single Windows agent by hardware ID (UUID from the agent).
func (h *WindowsHandler) GetDevice(c *gin.Context) {
	hardwareID := strings.TrimSpace(c.Param("hardwareId"))
	if hardwareID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing hardware id"})
		return
	}

	var device models.WindowsDevice
	if err := db.DB.Where("hardware_id = ?", hardwareID).First(&device).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
			return
		}

		log.Printf("[get-device] lookup failed: hardware_id=%q err=%v", hardwareID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to lookup device"})
		return
	}

	c.JSON(http.StatusOK, enrichDeviceJSON(device))
}

// DeleteDevice removes a Windows agent record and its queued commands.
func (h *WindowsHandler) DeleteDevice(c *gin.Context) {
	hardwareID := strings.TrimSpace(c.Param("hardwareId"))
	if hardwareID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing hardware id"})
		return
	}

	var device models.WindowsDevice
	if err := db.DB.Where("hardware_id = ?", hardwareID).First(&device).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
			return
		}

		log.Printf("[delete-device] lookup failed: hardware_id=%q err=%v", hardwareID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to lookup device"})
		return
	}

	if err := db.DB.Where("hardware_id = ?", hardwareID).Delete(&models.WindowsDeviceCommand{}).Error; err != nil {
		log.Printf("[delete-device] delete commands failed: hardware_id=%q err=%v", hardwareID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete device commands"})
		return
	}

	if err := deleteDirectDeviceApps(device.ID); err != nil {
		log.Printf("[delete-device] delete direct apps failed: hardware_id=%q err=%v", hardwareID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete direct app assignments"})
		return
	}

	if err := db.DB.Where("device_id = ?", device.ID).Delete(&models.DeviceAppStatus{}).Error; err != nil {
		log.Printf("[delete-device] delete app statuses failed: hardware_id=%q err=%v", hardwareID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete app deployment statuses"})
		return
	}

	if err := db.DB.Delete(&device).Error; err != nil {
		log.Printf("[delete-device] delete failed: hardware_id=%q err=%v", hardwareID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete device"})
		return
	}

	log.Printf("[delete-device] removed hardware_id=%q id=%d", hardwareID, device.ID)
	c.Status(http.StatusNoContent)
}

func parsePositiveInt(raw string, fallback int) int {
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 {
		return fallback
	}
	return value
}
