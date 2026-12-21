package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/models"
	"gorm.io/gorm"
)

const (
	enrollmentTokenPrefix    = "win-enroll-"
	orgEnrollmentTokenPrefix = "win-enroll-org-"
)

// GetEnrollmentSetup returns the shared org enrollment secret and universal MSI status.
func (h *WindowsHandler) GetEnrollmentSetup(c *gin.Context) {
	response, err := buildEnrollmentSetupResponse(c)
	if err != nil {
		log.Printf("[enrollment-setup] failed: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load enrollment setup"})
		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, response)
}

// CreateEnrollmentToken returns enrollment setup (legacy POST alias for the admin UI).
func (h *WindowsHandler) CreateEnrollmentToken(c *gin.Context) {
	h.GetEnrollmentSetup(c)
}

func buildEnrollmentSetupResponse(c *gin.Context) (models.EnrollmentSetupResponse, error) {
	issueToken := issueEnrollmentInvitation
	if allowSharedEnrollmentToken() {
		issueToken = getOrCreateOrgEnrollmentToken
	}
	orgToken, err := issueToken()
	if err != nil {
		return models.EnrollmentSetupResponse{}, err
	}

	return enrollmentSetup(c, orgToken), nil
}

func enrollmentSetup(c *gin.Context, token string) models.EnrollmentSetupResponse {
	response := models.EnrollmentSetupResponse{
		OrgEnrollmentSecret: token,
		BuildCommand:        buildMsiCommand(c),
	}

	if installer, ok := loadDefaultInstaller(); ok {
		response.PermanentFileURL = installer.PermanentFileURL
		response.InstallerConfigured = true
	}

	return response
}

var errEnrollmentSecretChanged = errors.New("enrollment secret changed")

// RegenerateEnrollmentSecret replaces only the shared secret shown to the operator.
func (h *WindowsHandler) RegenerateEnrollmentSecret(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !allowSharedEnrollmentToken() {
		c.JSON(http.StatusConflict, gin.H{"error": "shared enrollment is disabled"})
		return
	}
	var req struct {
		CurrentSecret string `json:"currentSecret" binding:"required,max=256"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || !isOrgEnrollmentToken(req.CurrentSecret) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "current enrollment secret required"})
		return
	}
	token, err := orgEnrollmentSecret(req.CurrentSecret)
	if errors.Is(err, errEnrollmentSecretChanged) {
		c.JSON(http.StatusConflict, gin.H{"error": "enrollment secret changed"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to regenerate enrollment secret"})
		return
	}
	c.JSON(http.StatusOK, enrollmentSetup(c, token))
}

func getOrCreateOrgEnrollmentToken() (string, error) {
	return orgEnrollmentSecret("")
}

// An empty expected value reads or initializes the secret. Serialize both paths
// so concurrent setup requests cannot create a second valid organization token.
func orgEnrollmentSecret(expected string) (string, error) {
	var token string
	err := db.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext('windows_org_enrollment_secret'))").Error; err != nil {
			return err
		}
		var current models.WindowsEnrollmentToken
		pattern := orgEnrollmentTokenPrefix + "%"
		err := tx.Where("token LIKE ?", pattern).Order("id ASC").First(&current).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if expected == "" && err == nil {
			token = current.Token
			return nil
		}
		if expected != "" {
			if current.Token != expected {
				return errEnrollmentSecretChanged
			}
			// Invalidate older duplicates and their installer links in the same transaction.
			if err := tx.Where("token LIKE ?", pattern).Delete(&models.WindowsEnrollmentToken{}).Error; err != nil {
				return err
			}
		}
		token, err = generateOrgEnrollmentToken()
		if err != nil {
			return err
		}
		return tx.Create(&models.WindowsEnrollmentToken{Token: token, CreatedAt: time.Now().UTC()}).Error
	})
	return token, err
}

func generateOrgEnrollmentToken() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("read random bytes: %w", err)
	}
	return orgEnrollmentTokenPrefix + hex.EncodeToString(buf), nil
}

func generateEnrollmentToken() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("read random bytes: %w", err)
	}
	return enrollmentTokenPrefix + hex.EncodeToString(buf), nil
}

func isOrgEnrollmentToken(token string) bool {
	return strings.HasPrefix(token, orgEnrollmentTokenPrefix)
}

const enrollmentInvitationTTL = 30 * time.Minute

var (
	errEnrollmentTokenInvalid = errors.New("invalid or expired enrollment token")
	errDeviceAlreadyEnrolled  = errors.New("device already enrolled")
)

func allowSharedEnrollmentToken() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("ALLOW_SHARED_WINDOWS_ENROLLMENT_TOKEN")), "true")
}

func issueEnrollmentInvitation() (string, error) {
	token, err := generateEnrollmentToken()
	if err != nil {
		return "", err
	}
	if err := db.DB.Create(&models.WindowsEnrollmentToken{Token: token, CreatedAt: time.Now().UTC()}).Error; err != nil {
		return "", err
	}
	return token, nil
}

func consumeEnrollmentToken(tx *gorm.DB, token, hardwareID string, now time.Time) error {
	if isOrgEnrollmentToken(token) {
		if !allowSharedEnrollmentToken() {
			return errEnrollmentTokenInvalid
		}
		var record models.WindowsEnrollmentToken
		err := tx.Where("token = ?", token).First(&record).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errEnrollmentTokenInvalid
		}
		return err
	}
	result := tx.Model(&models.WindowsEnrollmentToken{}).
		Where("token = ? AND used_at IS NULL AND created_at >= ?", token, now.Add(-enrollmentInvitationTTL)).
		Updates(map[string]interface{}{"used_at": now, "used_by_hwid": hardwareID})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errEnrollmentTokenInvalid
	}
	return nil
}

func buildMsiCommand(c *gin.Context) string {
	scheme := "https"
	if forwarded := c.GetHeader("X-Forwarded-Proto"); forwarded != "" {
		scheme = strings.TrimSpace(strings.Split(forwarded, ",")[0])
	} else if c.Request.TLS != nil {
		scheme = "https"
	} else if strings.HasPrefix(c.Request.Host, "localhost") || strings.HasPrefix(c.Request.Host, "127.0.0.1") {
		scheme = "http"
	}

	host := c.Request.Host
	if forwardedHost := c.GetHeader("X-Forwarded-Host"); forwardedHost != "" {
		host = strings.TrimSpace(strings.Split(forwardedHost, ",")[0])
	}

	if scheme != "https" && scheme != "http" || strings.ContainsAny(host, "\"$`\\\r\n") {
		return ""
	}
	return fmt.Sprintf(`.\build-agent.ps1 -Release -ServerUrl "%s://%s"`, scheme, host)
}
