package handlers

import (
	"crypto/subtle"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/auth"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// LegacyChangePassword serves the original console password change for bearer JWTs.
func LegacyChangePassword(jwtSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		subject, ok := legacyConsoleSubject(c, jwtSecret)
		if !ok {
			c.Status(http.StatusForbidden)
			return
		}
		if db.DB == nil {
			c.Status(http.StatusServiceUnavailable)
			return
		}

		var request struct {
			ID          uint    `json:"id"`
			Login       string  `json:"login"`
			OldPassword *string `json:"oldPassword"`
			NewPassword *string `json:"newPassword"`
		}
		if err := c.ShouldBindJSON(&request); err != nil {
			c.Status(http.StatusBadRequest)
			return
		}

		var profile legacyCurrentUserRow
		var message string
		var denied bool
		database := db.DB.WithContext(c.Request.Context()).Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
		err := database.Transaction(func(tx *gorm.DB) error {
			// Lock the account before checking its token and password so login and
			// concurrent changes observe a consistent pair.
			user, err := findPasswordLoginUser(tx, subject.Login)
			if errors.Is(err, gorm.ErrRecordNotFound) {
				denied = true
				return nil
			}
			if err != nil {
				return err
			}
			if user.AuthToken == nil || subtle.ConstantTimeCompare([]byte(*user.AuthToken), []byte(subject.AuthToken)) != 1 {
				denied = true
				return nil
			}
			if err := legacyCurrentUserQuery(tx).Where("u.id = ?", user.ID).Take(&profile).Error; err != nil {
				return err
			}
			if profile.PasswordReset {
				denied = true
				return nil
			}
			// Resolve the target from the authenticated account. The body login
			// can identify that same account by login or email.
			if user.ID != request.ID || (!strings.EqualFold(request.Login, profile.Login) &&
				(profile.Email == nil || !strings.EqualFold(request.Login, *profile.Email))) {
				message = "error.permission.denied"
				return nil
			}
			if request.NewPassword == nil || request.OldPassword == nil ||
				subtle.ConstantTimeCompare([]byte(auth.HashPasswordFromMD5(*request.OldPassword)), []byte(strings.ToUpper(user.Password))) != 1 {
				message = "error.password.wrong"
				return nil
			}
			if *request.NewPassword == "" {
				message = "error.password.empty"
				return nil
			}

			token, err := auth.GenerateAuthToken()
			if err != nil {
				return err
			}
			return tx.Model(&user.User).Updates(map[string]any{
				"password":           auth.HashPasswordFromMD5(*request.NewPassword),
				"authtoken":          token,
				"passwordreset":      false,
				"passwordresettoken": nil,
			}).Error
		})
		switch {
		case err != nil:
			log.Printf("[console-change-password] change failed (%T)", err)
			c.JSON(http.StatusOK, gin.H{"status": "ERROR", "message": "error.internal.server", "data": nil})
		case denied:
			c.Status(http.StatusForbidden)
		case message != "":
			c.JSON(http.StatusOK, gin.H{"status": "ERROR", "message": message, "data": nil})
		default:
			c.JSON(http.StatusOK, gin.H{"status": "OK", "message": "success.operation.completed", "data": profile.response()})
		}
	}
}
