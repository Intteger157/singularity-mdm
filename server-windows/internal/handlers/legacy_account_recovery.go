package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/auth"
	"golang.org/x/time/rate"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var legacyAccountToken = regexp.MustCompile(`^[A-Za-z0-9_-]{20,50}$`)
var legacySubmittedPassword = regexp.MustCompile(`^[a-fA-F0-9]{32}$`)

type LegacyAccountRecovery struct {
	Mail      LegacyMail
	customers LegacyCustomerWrites
	signup    LegacySignupOptions
	mailRate  *rate.Limiter
}

type LegacySignupOptions struct {
	Enabled, CopyDesign                                       bool
	DeviceLimit, SizeLimit, ExpiryDays, DeviceConfigurationID int
	ConfigurationIDs                                          []int
	AdminEmail, SupportEmail                                  string
}

func NewLegacyAccountRecovery(mail LegacyMail, customers LegacyCustomerWrites, signup LegacySignupOptions) *LegacyAccountRecovery {
	return &LegacyAccountRecovery{Mail: mail, customers: customers, signup: signup, mailRate: rate.NewLimiter(1, 10)}
}

func (recovery *LegacyAccountRecovery) SignupEnabled() bool {
	return recovery.signup.Enabled && recovery.Mail.Enabled()
}

func legacyCapability(c *gin.Context, allowed bool) {
	if allowed {
		legacyPublicData(c, nil)
	} else {
		c.JSON(http.StatusOK, gin.H{"status": "ERROR", "message": nil, "data": nil})
	}
}

func (recovery *LegacyAccountRecovery) CanRecover(c *gin.Context) {
	legacyCapability(c, recovery.Mail.Enabled())
}

func (recovery *LegacyAccountRecovery) CanSignup(c *gin.Context) {
	legacyCapability(c, recovery.SignupEnabled())
}

type legacyRecoveryAccount struct {
	ID, CustomerID int
	Login, Email   string
	ResetToken     string
	Language       string
}

func (recovery *LegacyAccountRecovery) Recover(c *gin.Context) {
	database := legacyRequestDB(c)
	login := c.Param("username")
	if database == nil || !recovery.Mail.Enabled() || len(login) > 100 || !recovery.mailRate.Allow() {
		legacyPublicData(c, nil)
		return
	}
	var account legacyRecoveryAccount
	err := database.Transaction(func(tx *gorm.DB) error {
		for _, column := range []string{"u.login", "u.email"} {
			err := tx.Table("users u").Select(`u.id, u.login, u.email, u.customerid AS customer_id,
				u.passwordresettoken AS reset_token, owner.language`).
				Joins("JOIN customers owner ON owner.id = u.customerid").
				Where("LOWER("+column+") = LOWER(?)", login).
				Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "u"}}).
				Take(&account).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				continue
			}
			if err != nil || account.Email == "" || account.ResetToken != "" {
				return err
			}
			account.ResetToken, err = auth.GenerateAuthToken()
			if err != nil {
				return err
			}
			return tx.Table("users").Where("id = ?", account.ID).Update("passwordresettoken", account.ResetToken).Error
		}
		return nil
	})
	if err == nil && account.Email != "" && account.ResetToken != "" {
		mail := recovery.Mail
		link := mail.link("passwordReset", account.ResetToken)
		title, body := mail.appName()+" password reset", "Use this link to reset your password:"
		if legacyMailLanguage(account.Language) == "ru" {
			title, body = "Сброс пароля "+mail.appName(), "Используйте эту ссылку для сброса пароля:"
		}
		message := mail.render(account.Language, mail.Templates.RecoverySubject, mail.Templates.RecoveryBody,
			legacyMailMessage{Subject: title, Body: body + "\r\n" + link}, "${passwordResetUrl}", link)
		mail.send(c.Request.Context(), account.Email, message)
	}
	legacyPublicData(c, nil)
}

func (recovery *LegacyAccountRecovery) ResetSettings(c *gin.Context) {
	token := c.Param("token")
	c.Header("Cache-Control", "no-store")
	database := legacyRequestDB(c)
	if database == nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	var account legacyRecoveryAccount
	if !legacyAccountToken.MatchString(token) {
		androidSyncResponse(c, "error.user.not.found")
		return
	}
	err := database.Table("users").Select("id, customerid AS customer_id").Where("passwordresettoken = ?", token).Take(&account).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		androidSyncResponse(c, "error.user.not.found")
		return
	}
	if err != nil {
		legacyPublicResult(c, err, "legacy-recovery-settings")
		return
	}
	LegacyConsoleSettings(c, database, legacyConsoleAccount{ID: account.ID, CustomerID: account.CustomerID})
}

func (recovery *LegacyAccountRecovery) ResetPassword(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request struct{ PasswordResetToken, NewPassword string }
	if !decodeLegacyJSON(c, &request) {
		return
	}
	if !legacyAccountToken.MatchString(request.PasswordResetToken) || !legacySubmittedPassword.MatchString(request.NewPassword) {
		androidSyncResponse(c, "error.user.not.found")
		return
	}
	database := legacyRequestDB(c)
	if database == nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	var profile legacyCurrentUserRow
	err := database.Transaction(func(tx *gorm.DB) error {
		var id int
		if err := tx.Table("users").Select("id").Where("passwordresettoken = ?", request.PasswordResetToken).
			Clauses(clause.Locking{Strength: "UPDATE"}).Take(&id).Error; err != nil {
			return err
		}
		values := map[string]any{}
		if err := legacySetPasswordColumns(values, request.NewPassword, false); err != nil {
			return err
		}
		// Password recovery leaves enrollment of a second factor intact.
		delete(values, "twofactorsecret")
		delete(values, "twofactoraccepted")
		if err := tx.Table("users").Where("id = ? AND passwordresettoken = ?", id, request.PasswordResetToken).Updates(values).Error; err != nil {
			return err
		}
		return legacyCurrentUserQuery(tx).Where("u.id = ?", id).Take(&profile).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		androidSyncResponse(c, "error.user.not.found")
		return
	}
	if err != nil {
		legacyPublicResult(c, err, "legacy-recovery-reset")
		return
	}
	legacyPublicData(c, profile.response())
}

type legacyPendingSignup struct {
	ID         int    `json:"id"`
	Email      string `json:"email"`
	Language   string `json:"language"`
	Token      string `json:"token"`
	SignupTime int64  `json:"signupTime" gorm:"column:signuptime"`
}

const legacySignupTokenAge = 24 * time.Hour

func (recovery *LegacyAccountRecovery) VerifyEmail(c *gin.Context) {
	if !recovery.SignupEnabled() {
		legacyCapability(c, false)
		return
	}
	var request struct{ Email, Language string }
	if !decodeLegacyJSON(c, &request) {
		return
	}
	request.Email = strings.ToLower(strings.TrimSpace(request.Email))
	email, err := legacyMailAddress(request.Email)
	if err != nil || email != request.Email || len(email) > 50 {
		c.Status(http.StatusBadRequest)
		return
	}
	if !recovery.mailRate.Allow() {
		c.Status(http.StatusTooManyRequests)
		return
	}
	database := legacyRequestDB(c)
	if database == nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	token, err := auth.GenerateAuthToken()
	if err != nil {
		legacyPublicResult(c, err, "legacy-signup-email")
		return
	}
	now := time.Now().UnixMilli()
	language := legacyMailLanguage(request.Language)
	err = database.Transaction(func(tx *gorm.DB) error {
		if err := lockLegacyCustomerDirectory(tx); err != nil {
			return err
		}
		var exists bool
		err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM users WHERE lower(email) = ?)
			OR EXISTS (SELECT 1 FROM customers WHERE lower(email) = ?)`, email, email).Row().Scan(&exists)
		if err != nil {
			return err
		}
		if exists {
			return legacyRejection("signup.email.used")
		}
		result := tx.Exec(`INSERT INTO pendingsignup (email, language, token, signuptime) VALUES (?, ?, ?, ?)
			ON CONFLICT (email) DO UPDATE SET language = EXCLUDED.language, token = EXCLUDED.token, signuptime = EXCLUDED.signuptime
			WHERE pendingsignup.signuptime IS NULL OR pendingsignup.signuptime <= ?`, email, language, token, now, now-60000)
		if result.Error == nil && result.RowsAffected == 0 {
			return legacyRejection("signup.email.used")
		}
		return result.Error
	})
	if err != nil {
		writeLegacyAction(c, err, "legacy-signup-email")
		return
	}
	mail := recovery.Mail
	link := mail.link("signupComplete", token)
	title, body := mail.appName()+" registration", "Verify your email address to continue:"
	if language == "ru" {
		title, body = "Регистрация в "+mail.appName(), "Подтвердите адрес электронной почты:"
	}
	message := mail.render(language, mail.Templates.SignupSubject, mail.Templates.SignupBody,
		legacyMailMessage{Subject: title, Body: body + "\r\n" + link}, "${signupCompleteUrl}", link)
	mail.send(c.Request.Context(), email, message)
	legacyPublicData(c, nil)
}

func legacyPendingSignupQuery(database *gorm.DB, token string) *gorm.DB {
	return database.Table("pendingsignup").Where("token = ? AND signuptime > ?", token, time.Now().Add(-legacySignupTokenAge).UnixMilli())
}

func (recovery *LegacyAccountRecovery) VerifyToken(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	token := c.Param("token")
	if !recovery.SignupEnabled() || !legacyAccountToken.MatchString(token) {
		androidSyncResponse(c, "error.notfound.object")
		return
	}
	database := legacyRequestDB(c)
	if database == nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	var signup legacyPendingSignup
	err := legacyPendingSignupQuery(database, token).Take(&signup).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		androidSyncResponse(c, "error.notfound.object")
	} else if err != nil {
		legacyPublicResult(c, err, "legacy-signup-token")
	} else {
		legacyPublicData(c, signup)
	}
}

func (recovery *LegacyAccountRecovery) Complete(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !recovery.SignupEnabled() {
		legacyCapability(c, false)
		return
	}
	var request struct{ Token, Name, FirstName, LastName, Company, Description, Passwd string }
	if !decodeLegacyJSON(c, &request) {
		return
	}
	if !legacyAccountToken.MatchString(request.Token) || !legacySubmittedPassword.MatchString(request.Passwd) {
		androidSyncResponse(c, "error.notfound.object")
		return
	}
	database := legacyRequestDB(c)
	if database == nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	root, err := os.OpenRoot(recovery.customers.Directory)
	if err != nil {
		legacyPublicResult(c, err, "legacy-signup-complete")
		return
	}
	defer root.Close()
	directory := uuid.NewString()
	var signup legacyPendingSignup
	var input legacyCustomerWrite
	err = database.Transaction(func(tx *gorm.DB) error {
		if err := lockLegacyCustomerDirectory(tx); err != nil {
			return err
		}
		if err := legacyPendingSignupQuery(tx, request.Token).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&signup).Error; err != nil {
			return err
		}
		expiry := time.Now().AddDate(0, 0, recovery.signup.ExpiryDays).UnixMilli()
		input = legacyCustomerWrite{
			Name: strings.TrimSpace(request.Name), FirstName: strings.TrimSpace(request.FirstName), LastName: strings.TrimSpace(request.LastName),
			Email: signup.Email, Language: signup.Language, Description: strings.TrimSpace(request.Company + "\n" + request.Description),
			CustomerStatus: "customer.new", DeviceLimit: recovery.signup.DeviceLimit, SizeLimit: recovery.signup.SizeLimit, ExpiryTime: &expiry,
			CopyDesign: recovery.signup.CopyDesign, DeviceConfigurationID: recovery.signup.DeviceConfigurationID,
			ConfigurationIDs: recovery.signup.ConfigurationIDs,
		}
		login := input.Name
		if err := checkLegacyCustomerWrite(tx, input, login); err != nil {
			return err
		}
		var master int
		if err := tx.Raw("SELECT id FROM customers WHERE master ORDER BY id LIMIT 1").Row().Scan(&master); err != nil {
			return err
		}
		if _, err := recovery.customers.create(tx, root, &input, master, directory, login, request.Passwd, false); err != nil {
			return err
		}
		return tx.Exec("DELETE FROM pendingsignup WHERE id = ? AND token = ?", signup.ID, signup.Token).Error
	})
	if err != nil {
		_ = root.Remove(directory)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			androidSyncResponse(c, "error.notfound.object")
		} else {
			writeLegacyAction(c, err, "legacy-signup-complete")
		}
		return
	}
	mail := recovery.Mail
	title, body := mail.appName()+" account created", "Your account is ready. Sign in as "
	if legacyMailLanguage(signup.Language) == "ru" {
		title, body = "Аккаунт "+mail.appName()+" создан", "Ваш аккаунт готов. Войдите под именем "
	}
	message := mail.render(signup.Language, mail.Templates.SignupCompleteSubject, mail.Templates.SignupCompleteBody,
		legacyMailMessage{Subject: title, Body: body + input.Name + ".\r\n" + mail.BaseURL, ReplyTo: recovery.signup.SupportEmail},
		"${firstName}", input.FirstName, "${lastName}", input.LastName, "${customerName}", input.Name,
		"${deviceLimit}", fmt.Sprint(input.DeviceLimit), "${sizeLimit}", fmt.Sprintf("%d Mb", input.SizeLimit),
		"${prefix}", input.Prefix, "${deviceIds}", fmt.Sprintf("%s001, %s002,%s003", input.Prefix, input.Prefix, input.Prefix))
	mail.send(c.Request.Context(), signup.Email, message)
	notice := legacyMailMessage{Subject: mail.appName() + " registration", Body: "New organization: " + input.Name}
	for _, address := range []string{recovery.signup.AdminEmail, recovery.signup.SupportEmail} {
		mail.send(c.Request.Context(), address, notice)
	}
	recovery.customers.subscribe(c.Request.Context(), input, "self_signup")
	legacyPublicData(c, nil)
}
