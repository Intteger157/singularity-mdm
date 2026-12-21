package handlers

import (
	"crypto/subtle"
	"encoding/json"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/auth"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"gorm.io/gorm"
)

type legacyCurrentUserRow struct {
	ID                  uint    `json:"id"`
	Login               string  `json:"login"`
	Name                *string `json:"name,omitempty"`
	Email               *string `json:"email,omitempty"`
	CustomerID          int     `json:"customerId"`
	MasterCustomer      bool    `json:"masterCustomer"`
	AllDevicesAvailable bool    `json:"allDevicesAvailable"`
	AllConfigAvailable  bool    `json:"allConfigAvailable"`
	PasswordReset       bool    `json:"passwordReset"`
	TwoFactorAccepted   bool    `json:"twoFactorAccepted"`
	LastLoginFail       int64   `json:"lastLoginFail"`
	AuthToken           string  `json:"-"`
	RoleID              uint    `json:"-"`
	RoleName            string  `json:"-"`
	RoleSuperAdmin      bool    `json:"-"`
	PermissionsJSON     string  `json:"-"`
	GroupsJSON          string  `json:"-"`
	ConfigurationsJSON  string  `json:"-"`
}

func (row legacyCurrentUserRow) response() any {
	return row.profileResponse(false)
}

func (row legacyCurrentUserRow) profileResponse(editable bool) any {
	return struct {
		legacyCurrentUserRow
		UserRole       gin.H           `json:"userRole"`
		Groups         json.RawMessage `json:"groups"`
		Configurations json.RawMessage `json:"configurations"`
		TwoFactor      bool            `json:"twoFactor"`
		Editable       bool            `json:"editable"`
		SingleCustomer bool            `json:"singleCustomer"`
		SuperAdmin     bool            `json:"superAdmin"`
	}{
		legacyCurrentUserRow: row,
		UserRole: gin.H{
			"id":          row.RoleID,
			"name":        row.RoleName,
			"superAdmin":  row.RoleSuperAdmin,
			"description": nil,
			"permissions": json.RawMessage(row.PermissionsJSON),
		},
		Groups:         json.RawMessage(row.GroupsJSON),
		Configurations: json.RawMessage(row.ConfigurationsJSON),
		SuperAdmin:     row.RoleSuperAdmin,
		Editable:       editable,
	}
}

// LegacyCurrentUser serves the legacy console profile for clients using a bearer JWT.
func LegacyCurrentUser(jwtSecret string) gin.HandlerFunc {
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

		// MyBatis searches the Java login first and falls back to email only
		// when the account cannot be found by login.
		for _, column := range []string{"u.login", "u.email"} {
			var users []legacyCurrentUserRow
			err := legacyCurrentUserQuery(db.DB.WithContext(c.Request.Context())).
				Where("LOWER("+column+") = LOWER(?)", subject.Login).
				Limit(2).Scan(&users).Error
			if err != nil {
				log.Printf("[console-current-user] load profile: %v", err)
				c.Status(http.StatusInternalServerError)
				return
			}
			if len(users) == 0 {
				continue
			}
			if len(users) != 1 || users[0].PasswordReset ||
				subtle.ConstantTimeCompare([]byte(users[0].AuthToken), []byte(subject.AuthToken)) != 1 {
				break
			}
			c.JSON(http.StatusOK, gin.H{"status": "OK", "message": nil, "data": users[0].response()})
			return
		}
		c.Status(http.StatusForbidden)
	}
}

func legacyConsoleSubject(c *gin.Context, jwtSecret string) (auth.ConsoleJWTSubject, bool) {
	if c.GetHeader("Authorization") == "" {
		subject, ok := c.Get(legacyCookieSubject)
		if ok {
			return subject.(auth.ConsoleJWTSubject), true
		}
	}
	raw, bearer := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if !bearer || raw == "" {
		return auth.ConsoleJWTSubject{}, false
	}
	subject, err := auth.ParseConsoleJWT(jwtSecret, raw)
	return subject, err == nil && subject.Login != "" && subject.AuthToken != ""
}

func legacyCurrentUserQuery(database *gorm.DB) *gorm.DB {
	return database.Table("users u").Select(legacyCurrentUserColumns).
		Joins("JOIN customers c ON c.id = u.customerid").
		Joins("JOIN userroles r ON r.id = u.userroleid")
}

const legacyCurrentUserColumns = `
	u.id, u.login, u.name, u.email, u.customerid AS customer_id, c.master AS master_customer,
	u.alldevicesavailable AS all_devices_available, u.allconfigavailable AS all_config_available,
	u.passwordreset AS password_reset, u.twofactoraccepted AS two_factor_accepted,
	u.lastloginfail AS last_login_fail, u.authtoken AS auth_token,
	r.id AS role_id, r.name AS role_name, r.superadmin AS role_super_admin,
	COALESCE((
		SELECT jsonb_agg(jsonb_build_object('id', p.id, 'name', p.name, 'superAdmin', p.superadmin,
			'description', NULL) ORDER BY p.id)
		FROM permissions p
		WHERE EXISTS (SELECT 1 FROM userrolepermissions urp WHERE urp.roleid = r.id AND urp.permissionid = p.id)
	), '[]'::jsonb)::text AS permissions_json,
	COALESCE((
		SELECT jsonb_agg(jsonb_build_object('id', g.id, 'name', g.name) ORDER BY g.id)
		FROM groups g
		WHERE EXISTS (SELECT 1 FROM userdevicegroupsaccess uga WHERE uga.userid = u.id AND uga.groupid = g.id)
	), '[]'::jsonb)::text AS groups_json,
	COALESCE((
		SELECT jsonb_agg(jsonb_build_object('id', cfg.id, 'name', cfg.name) ORDER BY cfg.id)
		FROM configurations cfg
		WHERE EXISTS (SELECT 1 FROM userconfigurationaccess uca WHERE uca.userid = u.id AND uca.configurationid = cfg.id)
	), '[]'::jsonb)::text AS configurations_json
`
