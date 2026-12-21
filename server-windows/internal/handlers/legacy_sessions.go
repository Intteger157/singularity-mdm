package handlers

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/auth"
	"gorm.io/gorm"
)

const legacyCookieName = "JSESSIONID"
const legacyCookieSubject = "legacy-console-subject"

type legacySession struct {
	subject auth.ConsoleJWTSubject
	expires time.Time
	idle    time.Duration
}

type LegacySessions struct {
	lock     sync.Mutex
	entries  map[string]legacySession
	baseURL  string
	path     string
	secure   bool
	rsaKey   *rsa.PrivateKey
	public64 string
}

func NewLegacySessions(baseURL, contextPath string, keyDER []byte) (*LegacySessions, error) {
	sessions := &LegacySessions{
		entries: make(map[string]legacySession), baseURL: baseURL,
		path: strings.TrimRight(contextPath, "/") + "/", secure: strings.HasPrefix(baseURL, "https://"),
	}
	if len(keyDER) > 0 {
		key, err := x509.ParsePKCS8PrivateKey(keyDER)
		if err != nil {
			return nil, err
		}
		var ok bool
		sessions.rsaKey, ok = key.(*rsa.PrivateKey)
		if !ok {
			return nil, errors.New("legacy RSA key has the wrong type")
		}
		public, err := x509.MarshalPKIXPublicKey(&sessions.rsaKey.PublicKey)
		if err != nil {
			return nil, err
		}
		sessions.public64 = base64.StdEncoding.EncodeToString(public)
	}
	return sessions, nil
}

func (sessions *LegacySessions) sameOrigin(c *gin.Context) bool {
	switch c.GetHeader("Sec-Fetch-Site") {
	case "cross-site", "same-site":
		return false
	}
	origin := c.GetHeader("Origin")
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil {
		return false
	}
	configured, err := url.Parse(sessions.baseURL)
	if err != nil {
		return false
	}
	if configured.Host != "" {
		return parsed.Host == configured.Host && parsed.Scheme == configured.Scheme
	}
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	return parsed.Host == c.Request.Host && parsed.Scheme == scheme
}

func (sessions *LegacySessions) Authorize(c *gin.Context) {
	if c.GetHeader("Authorization") != "" || !strings.HasPrefix(c.Request.URL.Path, "/rest/") {
		return
	}
	id, err := c.Cookie(legacyCookieName)
	if err != nil || len(id) != 43 || !sessions.sameOrigin(c) {
		return
	}
	now := time.Now()
	sessions.lock.Lock()
	entry, ok := sessions.entries[id]
	if ok && now.Before(entry.expires) {
		entry.expires = now.Add(entry.idle)
		sessions.entries[id] = entry
	} else {
		delete(sessions.entries, id)
		ok = false
	}
	sessions.lock.Unlock()
	if ok {
		c.Set(legacyCookieSubject, entry.subject)
	}
}

func (sessions *LegacySessions) setCookie(c *gin.Context, id string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: legacyCookieName, Value: id, Path: sessions.path, MaxAge: maxAge,
		HttpOnly: true, Secure: sessions.secure || c.Request.TLS != nil, SameSite: http.SameSiteStrictMode,
	})
	c.Header("Cache-Control", "no-store")
}

func (sessions *LegacySessions) start(c *gin.Context, profile legacySessionProfile) bool {
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return false
	}
	id := base64.RawURLEncoding.EncodeToString(random[:])
	previousID, _ := c.Cookie(legacyCookieName)
	now := time.Now()
	idle := 30 * time.Minute
	if profile.IdleLogout > 0 {
		idle = time.Duration(profile.IdleLogout) * time.Minute
	}
	sessions.lock.Lock()
	defer sessions.lock.Unlock()
	delete(sessions.entries, previousID)
	if len(sessions.entries) >= 10000 {
		for key, entry := range sessions.entries {
			if !now.Before(entry.expires) {
				delete(sessions.entries, key)
			}
		}
		if len(sessions.entries) >= 10000 {
			return false
		}
	}
	sessions.entries[id] = legacySession{
		subject: auth.ConsoleJWTSubject{Login: profile.User.Login, AuthToken: profile.User.AuthToken},
		expires: now.Add(idle), idle: idle,
	}
	sessions.setCookie(c, id, 0)
	return true
}

type legacySessionProfile struct {
	User               legacyCurrentUserRow `gorm:"embedded"`
	IdleLogout         int
	SetupTwoFactor     bool
	SingleCustomer     bool
	PasswordResetToken *string
}

func loadLegacySessionProfile(database *gorm.DB, login string) (legacySessionProfile, error) {
	var profile legacySessionProfile
	err := legacyCurrentUserQuery(database).Select(legacyCurrentUserColumns+`,
		COALESCE(s.idlelogout, 0) AS idle_logout, COALESCE(s.twofactor, false) AS setup_two_factor,
		NOT EXISTS (SELECT 1 FROM customers WHERE id > 1) AS single_customer,
		u.passwordresettoken AS password_reset_token`).
		Joins("LEFT JOIN settings s ON s.customerid = u.customerid").
		Where("u.login = ?", login).Take(&profile).Error
	return profile, err
}

func (profile legacySessionProfile) view(recovery bool) any {
	user := profile.User
	view := gin.H{
		"id": user.ID, "login": user.Login, "name": user.Name, "email": user.Email,
		"customerId": user.CustomerID, "masterCustomer": user.MasterCustomer, "editable": false,
		"superAdmin": user.RoleSuperAdmin, "allDevicesAvailable": user.AllDevicesAvailable,
		"allConfigAvailable": user.AllConfigAvailable, "passwordReset": user.PasswordReset,
		"twoFactor": nil, "twoFactorAccepted": user.TwoFactorAccepted, "idleLogout": profile.IdleLogout,
		"singleCustomer": profile.SingleCustomer, "authToken": nil, "passwordResetToken": nil,
		"userRole": gin.H{"id": user.RoleID, "name": user.RoleName, "superAdmin": user.RoleSuperAdmin,
			"permissions": json.RawMessage(user.PermissionsJSON)},
		"groups": json.RawMessage(user.GroupsJSON), "configurations": json.RawMessage(user.ConfigurationsJSON),
	}
	if recovery {
		view["passwordResetToken"] = profile.PasswordResetToken
	} else {
		view["authToken"] = user.AuthToken
	}
	return view
}

func (sessions *LegacySessions) Login(jwtSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !sessions.sameOrigin(c) {
			c.Status(http.StatusForbidden)
			return
		}
		var credentials struct{ Login, Password string }
		if !decodeLegacyJSON(c, &credentials) {
			return
		}
		c.Header("Cache-Control", "no-store")
		database := legacyRequestDB(c)
		if database == nil || jwtSecret == "" {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		start := time.Now()
		if sessions.rsaKey != nil {
			// The Java client encrypts a 32-byte MD5 string. Use the fixed
			// length API to keep padding failures indistinguishable from an
			// incorrect decrypted password.
			var value [32]byte
			encrypted, err := base64.StdEncoding.DecodeString(credentials.Password)
			if err != nil || len(encrypted) != sessions.rsaKey.Size() {
				legacyLoginRejected(c, start)
				return
			}
			if _, err := rand.Read(value[:]); err != nil {
				legacyLoginRejected(c, start)
				return
			}
			if err := rsa.DecryptPKCS1v15SessionKey(nil, sessions.rsaKey, encrypted, value[:]); err != nil {
				legacyLoginRejected(c, start)
				return
			}
			credentials.Password = string(value[:])
		}
		if credentials.Login == "" || credentials.Password == "" {
			legacyLoginRejected(c, start)
			return
		}
		token, err := loginConsoleWithPassword(c.Request.Context(), database, jwtSecret, credentials.Login, credentials.Password)
		if errors.Is(err, errConsoleLoginRejected) {
			legacyLoginRejected(c, start)
			return
		}
		if err != nil {
			legacyPublicResult(c, err, "legacy-session-login")
			return
		}
		subject, err := auth.ParseConsoleJWT(jwtSecret, token)
		if err != nil {
			legacyPublicResult(c, err, "legacy-session-login")
			return
		}
		profile, err := loadLegacySessionProfile(database, subject.Login)
		if err != nil {
			legacyPublicResult(c, err, "legacy-session-login")
			return
		}
		if profile.User.PasswordReset && profile.User.AuthToken == subject.AuthToken {
			legacyPublicData(c, profile.view(true))
			return
		}
		if profile.User.AuthToken != subject.AuthToken || profile.User.PasswordReset || profile.SetupTwoFactor || !sessions.start(c, profile) {
			legacyLoginRejected(c, start)
			return
		}
		legacyPublicData(c, profile.view(false))
	}
}

func legacyLoginRejected(c *gin.Context, start time.Time) {
	timer := time.NewTimer(time.Until(start.Add(consoleLoginFailureDelay)))
	defer timer.Stop()
	select {
	case <-c.Request.Context().Done():
	case <-timer.C:
		c.JSON(http.StatusOK, gin.H{"status": "ERROR", "message": nil, "data": nil})
	}
}

func (sessions *LegacySessions) Logout(c *gin.Context) {
	if !sessions.sameOrigin(c) {
		c.Status(http.StatusForbidden)
		return
	}
	if id, err := c.Cookie(legacyCookieName); err == nil {
		sessions.lock.Lock()
		delete(sessions.entries, id)
		sessions.lock.Unlock()
	}
	sessions.setCookie(c, "", -1)
	c.Status(http.StatusNoContent)
}

func (sessions *LegacySessions) Options(signup, recover bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		var key *string
		if sessions.public64 != "" {
			key = &sessions.public64
		}
		legacyPublicData(c, gin.H{"signup": signup, "recover": recover, "publicKey": key})
	}
}

func (sessions *LegacySessions) Impersonate(orgAdminRoleID int, customer bool) func(*gin.Context, *gorm.DB, legacyConsoleAccount) {
	return func(c *gin.Context, database *gorm.DB, actor legacyConsoleAccount) {
		id, ok := parseLegacyRouteID(c, "id")
		if !ok {
			return
		}
		if !sessions.sameOrigin(c) || (!actor.SuperAdmin && (customer || actor.RoleID != orgAdminRoleID)) {
			androidSyncResponse(c, "error.permission.denied")
			return
		}
		var profile legacySessionProfile
		err := database.Transaction(func(tx *gorm.DB) error {
			var target struct {
				ID, CustomerID int
				Login          string
				SuperAdmin     bool
			}
			query := tx.Table("users u").Select("u.id, u.login, u.customerid AS customer_id, r.superadmin AS super_admin").
				Joins("JOIN userroles r ON r.id = u.userroleid")
			if customer {
				query = query.Where("u.customerid = ? AND u.userroleid = ?", id, orgAdminRoleID).Order("u.id")
			} else {
				query = query.Where("u.id = ?", id)
			}
			if err := query.Take(&target).Error; err != nil {
				if customer && errors.Is(err, gorm.ErrRecordNotFound) {
					return legacyRejection("error.notfound.customer.admin")
				}
				return err
			}
			if !actor.SuperAdmin && (target.CustomerID != actor.CustomerID || target.SuperAdmin) {
				return errLegacyConsoleScope
			}
			var err error
			profile, err = loadLegacySessionProfile(tx, target.Login)
			if err != nil {
				return err
			}
			if profile.User.PasswordReset || profile.SetupTwoFactor {
				return errLegacyConsoleScope
			}
			if profile.User.AuthToken == "" {
				profile.User.AuthToken, err = auth.GenerateAuthToken()
				if err != nil {
					return err
				}
				if err := tx.Raw("UPDATE users SET authtoken = COALESCE(NULLIF(authtoken, ''), ?) WHERE id = ? RETURNING authtoken",
					profile.User.AuthToken, target.ID).Row().Scan(&profile.User.AuthToken); err != nil {
					return err
				}
			}
			return auditLegacyConsoleMutation(c, tx, actor, "impersonate.user", gin.H{"id": target.ID, "customerId": target.CustomerID})
		})
		if err != nil {
			writeLegacyAction(c, err, "legacy-session-impersonation")
			return
		}
		if !sessions.start(c, profile) {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		legacyPublicData(c, profile.view(false))
	}
}
