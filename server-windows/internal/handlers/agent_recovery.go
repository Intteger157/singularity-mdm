package handlers

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const agentRecoveryPrefix = "win-recover-"

func agentRecoveryDigest(token string, deviceID uint) string {
	sum := sha256.Sum256([]byte(token + ":" + strconv.FormatUint(uint64(deviceID), 10)))
	return agentRecoveryPrefix + hex.EncodeToString(sum[:])
}

func lockRecoveryDevice(tx *gorm.DB, hardwareID string) (uint, error) {
	var device models.WindowsDevice
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Select("id").Where("hardware_id = ?", hardwareID).Take(&device).Error
	return device.ID, err
}

// IssueAgentRecovery issues a one-time invitation for an existing device.
func (h *WindowsHandler) IssueAgentRecovery(c *gin.Context) {
	if db.DB == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
		return
	}
	hardwareID := c.Param("hardwareId")
	token, err := generateEnrollmentToken()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to issue recovery invitation"})
		return
	}
	token = agentRecoveryPrefix + token[len(enrollmentTokenPrefix):]
	now := time.Now().UTC()
	err = db.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		deviceID, err := lockRecoveryDevice(tx, hardwareID)
		if err != nil {
			return err
		}
		if err := tx.Where("used_by_hwid = ? AND token LIKE ? AND used_at IS NULL", hardwareID, agentRecoveryPrefix+"%").
			Delete(&models.WindowsEnrollmentToken{}).Error; err != nil {
			return err
		}
		return tx.Create(&models.WindowsEnrollmentToken{
			Token: agentRecoveryDigest(token, deviceID), CreatedAt: now, UsedByHWID: hardwareID,
		}).Error
	})
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to issue recovery invitation"})
	default:
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{"token": token, "expiresAt": now.Add(enrollmentInvitationTTL)})
	}
}

func (h *WindowsHandler) recoverAgent(c *gin.Context, req models.EnrollRequest, rawToken, hash string) {
	err := db.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		deviceID, err := lockRecoveryDevice(tx, req.HardwareID)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		result := tx.Model(&models.WindowsEnrollmentToken{}).
			Where("token = ? AND used_by_hwid = ? AND used_at IS NULL AND created_at >= ?",
				agentRecoveryDigest(req.EnrollmentToken, deviceID), req.HardwareID, now.Add(-enrollmentInvitationTTL)).
			Update("used_at", now)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errEnrollmentTokenInvalid
		}
		return tx.Model(&models.WindowsDevice{}).Where("id = ?", deviceID).
			Update("agent_token_hash", hash).Error
	})
	switch {
	case errors.Is(err, errEnrollmentTokenInvalid), errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired recovery invitation"})
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to recover agent"})
	default:
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, models.EnrollResponse{AuthToken: rawToken})
	}
}
