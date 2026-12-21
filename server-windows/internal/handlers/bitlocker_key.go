package handlers

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/middleware"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/models"
	"gorm.io/gorm"
)

type submitBitLockerKeyRequest struct {
	RecoveryKey  string `json:"recoveryKey"`
	BitLockerKey string `json:"bitlocker_key"`
}

func (req submitBitLockerKeyRequest) normalizedKey() string {
	if key := strings.TrimSpace(req.RecoveryKey); key != "" {
		return key
	}
	return strings.TrimSpace(req.BitLockerKey)
}

// SubmitBitLockerKey stores a BitLocker recovery password reported by the agent.
func (h *WindowsHandler) SubmitBitLockerKey(c *gin.Context) {
	deviceID := strings.TrimSpace(c.GetHeader("X-Device-Id"))
	if deviceID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing X-Device-Id header"})
		return
	}

	hardwareID := strings.TrimSpace(c.Param("hardwareId"))
	if hardwareID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing hardware id"})
		return
	}
	if hardwareID != deviceID {
		c.JSON(http.StatusForbidden, gin.H{"error": "hardware id mismatch"})
		return
	}

	var req submitBitLockerKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	recoveryKey := req.normalizedKey()
	if recoveryKey == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "recovery key is required"})
		return
	}

	var device models.WindowsDevice
	if err := db.DB.Where("hardware_id = ?", hardwareID).First(&device).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
			return
		}
		log.Printf("[bitlocker-key] lookup failed: hardware_id=%q err=%v", hardwareID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to lookup device"})
		return
	}

	ciphertext, err := sealBitLockerRecovery(hardwareID, recoveryKey)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "recovery key escrow is unavailable"})
		return
	}
	device.BitLockerKey = ciphertext
	device.DiskEncrypted = true
	if strings.TrimSpace(device.EncryptionStatus) == "" {
		device.EncryptionStatus = "on"
	}

	if err := db.DB.Omit("AgentTokenHash").Save(&device).Error; err != nil {
		log.Printf("[bitlocker-key] save failed: hardware_id=%q", hardwareID)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save recovery key"})
		return
	}

	log.Printf("[bitlocker-key] stored recovery key for hardware_id=%q", hardwareID)
	c.Status(http.StatusOK)
}

func (h *WindowsHandler) RevealBitLockerRecovery(c *gin.Context) {
	operator, ok := middleware.CurrentUser(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	hardwareID := strings.TrimSpace(c.Param("hardwareId"))
	c.Header("Cache-Control", "no-store")
	var device models.WindowsDevice
	err := db.DB.WithContext(c.Request.Context()).Select("id", "bit_locker_key").Where("hardware_id = ?", hardwareID).First(&device).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && device.BitLockerKey == "") {
		c.JSON(http.StatusNotFound, gin.H{"error": "recovery key is unavailable"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to retrieve recovery key"})
		return
	}

	var recoveryKey string
	if strings.HasPrefix(device.BitLockerKey, escrowPrefix) {
		recoveryKey, err = openBitLockerRecovery(hardwareID, device.BitLockerKey)
	} else {
		// Encrypt legacy records before disclosing them.
		recoveryKey = device.BitLockerKey
		var ciphertext string
		ciphertext, err = sealBitLockerRecovery(hardwareID, recoveryKey)
		if err == nil {
			result := db.DB.WithContext(c.Request.Context()).Model(&models.WindowsDevice{}).
				Where("id = ? AND bit_locker_key = ?", device.ID, device.BitLockerKey).
				Update("bit_locker_key", ciphertext)
			err = result.Error
			if err == nil && result.RowsAffected != 1 {
				c.JSON(http.StatusConflict, gin.H{"error": "recovery key changed; retry"})
				return
			}
		}
	}
	if err != nil {
		log.Printf("[bitlocker-key] escrow unavailable: hardware_id=%q", hardwareID)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "recovery key escrow is unavailable"})
		return
	}
	log.Printf("[bitlocker-key] revealed: operator=%d hardware_id=%q", operator.ID, hardwareID)
	c.JSON(http.StatusOK, gin.H{"recoveryKey": recoveryKey})
}
