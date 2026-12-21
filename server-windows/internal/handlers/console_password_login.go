package handlers

import (
	"context"
	"crypto/subtle"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/auth"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const consoleLoginFailureDelay = time.Second

var errConsoleLoginRejected = errors.New("invalid console credentials")

type passwordLoginUser struct {
	models.User
	LastLoginFail int64 `gorm:"column:lastloginfail"`
}

// ConsolePasswordLogin serves the Java console login contract on Go.
func ConsolePasswordLogin(jwtSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		var credentials struct {
			Login    *string `json:"login"`
			Password *string `json:"password"`
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10)
		if err := c.ShouldBindJSON(&credentials); err != nil || credentials.Login == nil || credentials.Password == nil {
			c.Status(http.StatusBadRequest)
			return
		}
		if strings.TrimSpace(jwtSecret) == "" {
			c.Status(http.StatusServiceUnavailable)
			return
		}

		ctx := c.Request.Context()
		started := time.Now()
		token, err := loginConsoleWithPassword(ctx, db.DB, jwtSecret, *credentials.Login, *credentials.Password)
		switch {
		case errors.Is(err, errConsoleLoginRejected):
			// Match the Java delay without holding database locks while waiting.
			timer := time.NewTimer(time.Until(started.Add(consoleLoginFailureDelay)))
			defer timer.Stop()
			select {
			case <-ctx.Done():
			case <-timer.C:
				c.Status(http.StatusUnauthorized)
			}
		case err != nil:
			log.Printf("[console-login] login failed: %v", err)
			c.Status(http.StatusInternalServerError)
		default:
			c.Header("Authorization", "Bearer "+token)
			c.JSON(http.StatusOK, gin.H{"id_token": token})
		}
	}
}

func loginConsoleWithPassword(ctx context.Context, database *gorm.DB, jwtSecret, login, password string) (string, error) {
	var token string
	var customerID int
	var loginTime int64
	err := database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		user, err := findPasswordLoginUser(tx, login)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}

		loginTime = time.Now().UnixMilli()
		if user.LastLoginFail > loginTime-consoleLoginFailureDelay.Milliseconds() {
			return nil
		}
		calculated := auth.HashPasswordFromMD5(password)
		if subtle.ConstantTimeCompare([]byte(calculated), []byte(strings.ToUpper(user.Password))) != 1 {
			return tx.Model(&user.User).Update("lastloginfail", loginTime).Error
		}

		authToken, err := ensureConsoleAuthToken(tx, &user.User)
		if err != nil {
			return err
		}
		token, err = auth.MintConsoleJWT(jwtSecret, user.Login, authToken, false)
		customerID = user.CustomerID
		return err
	})
	if err != nil {
		return "", err
	}
	if token == "" {
		return "", errConsoleLoginRejected
	}

	// A failure to record customer activity does not invalidate the login.
	if err := database.WithContext(ctx).Table("customers").
		Where("id = ? AND (lastlogintime IS NULL OR lastlogintime < ?)", customerID, loginTime).
		Update("lastlogintime", loginTime).Error; err != nil {
		log.Printf("[console-login] record customer activity: %v", err)
	}
	return token, nil
}

func findPasswordLoginUser(tx *gorm.DB, login string) (passwordLoginUser, error) {
	// Java checks login before email and rejects an ambiguous match.
	for _, condition := range []string{"LOWER(users.login) = LOWER(?)", "LOWER(users.email) = LOWER(?)"} {
		var matches []passwordLoginUser
		err := tx.Model(&models.User{}).
			Select("users.id, users.login, users.password, users.authtoken, users.customerid, users.lastloginfail").
			Joins("JOIN customers ON customers.id = users.customerid").
			Joins("JOIN userroles ON userroles.id = users.userroleid").
			Where(condition, login).
			Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "users"}}).
			Limit(2).Find(&matches).Error
		if err != nil {
			return passwordLoginUser{}, err
		}
		switch len(matches) {
		case 0:
			continue
		case 1:
			return matches[0], nil
		default:
			return passwordLoginUser{}, errors.New("ambiguous console user")
		}
	}
	return passwordLoginUser{}, gorm.ErrRecordNotFound
}
