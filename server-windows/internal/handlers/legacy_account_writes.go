package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/auth"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var legacyReturningID = clause.Returning{Columns: []clause.Column{{Name: "id"}}}

type legacyAccountWrite struct {
	ID                  int
	Login               string
	Name                *string
	Email               *string
	NewPassword         *string
	UserRole            legacyConsoleRole
	AllDevicesAvailable bool
	AllConfigAvailable  bool
	Groups              []legacyNamedItem
	Configurations      []legacyNamedItem
}

type legacyNamedItem struct {
	ID   int
	Name string
}

type legacyRejection string

func (rejection legacyRejection) Error() string { return string(rejection) }

func writeLegacyAction(c *gin.Context, err error, route string) {
	var rejection legacyRejection
	if errors.As(err, &rejection) {
		androidSyncResponse(c, string(rejection))
		return
	}
	writeLegacyConsoleMutation(c, err, route)
}

func LegacyUserManagement(orgAdminRoleID int, handler func(*gin.Context, *gorm.DB, legacyConsoleAccount)) func(*gin.Context, *gorm.DB, legacyConsoleAccount) {
	return func(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
		if !user.SuperAdmin && user.RoleID != orgAdminRoleID {
			androidSyncResponse(c, "error.permission.denied")
			return
		}
		handler(c, database, user)
	}
}

func LegacyUserManagementHandler(jwtSecret string, orgAdminRoleID int) func(func(*gin.Context, *gorm.DB, legacyConsoleAccount)) gin.HandlerFunc {
	console := LegacyConsoleLookup(jwtSecret, "")
	return func(handler func(*gin.Context, *gorm.DB, legacyConsoleAccount)) gin.HandlerFunc {
		return console(LegacyUserManagement(orgAdminRoleID, handler))
	}
}

func LegacyRoleManagementHandler(jwtSecret string, orgAdminRoleID int) func(func(*gin.Context, *gorm.DB, legacyConsoleAccount)) gin.HandlerFunc {
	console := LegacyConsoleLookup(jwtSecret, "")
	return func(handler func(*gin.Context, *gorm.DB, legacyConsoleAccount)) gin.HandlerFunc {
		return console(LegacyRoleManagement(orgAdminRoleID, handler))
	}
}

func lockLegacyAccountNames(tx *gorm.DB) error {
	return tx.Exec("SELECT pg_advisory_xact_lock(hashtext('hmdm.legacy.account.names'))").Error
}

func checkLegacyAccountName(tx *gorm.DB, id int, column, value string) error {
	if value == "" {
		return nil
	}
	var count int64
	if err := tx.Table("users").Where("id <> ? AND LOWER("+column+") = LOWER(?)", id, value).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return legacyRejection("error.duplicate." + column)
	}
	return nil
}

func LegacySaveUser(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	input := legacyAccountWrite{AllDevicesAvailable: true, AllConfigAvailable: true}
	if !decodeLegacyJSON(c, &input) {
		return
	}
	if strings.TrimSpace(input.Login) == "" || input.UserRole.ID < 1 || input.ID < 0 {
		c.Status(http.StatusBadRequest)
		return
	}
	if input.ID == 0 && (input.NewPassword == nil || *input.NewPassword == "") {
		androidSyncResponse(c, "error.password.empty")
		return
	}
	err := database.Transaction(func(tx *gorm.DB) error {
		if err := lockLegacyAccountNames(tx); err != nil {
			return err
		}
		var role legacyConsoleRole
		err := tx.Table("userroles").Where("id = ? AND (NOT superadmin OR ?)", input.UserRole.ID, user.SuperAdmin).Take(&role).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errLegacyConsoleScope
		}
		if err != nil {
			return err
		}
		if input.ID != 0 {
			var current struct {
				ID     int
				RoleID int
			}
			err := tx.Raw(`SELECT u.id, u.userroleid FROM users u JOIN userroles r ON r.id = u.userroleid WHERE u.id = ? AND u.customerid = ? AND (NOT r.superadmin OR ?) FOR UPDATE OF u`, input.ID, user.CustomerID, user.SuperAdmin).Row().Scan(&current.ID, &current.RoleID)
			if err != nil {
				return errLegacyConsoleScope
			}
			if input.ID == user.ID && role.ID != current.RoleID {
				return errLegacyConsoleScope
			}
		}
		if err := checkLegacyAccountName(tx, input.ID, "login", input.Login); err != nil {
			return err
		}
		if input.Email != nil {
			if err := checkLegacyAccountName(tx, input.ID, "email", *input.Email); err != nil {
				return err
			}
		}
		values := map[string]any{"login": input.Login, "name": input.Name, "email": input.Email, "userroleid": role.ID,
			"alldevicesavailable": input.AllDevicesAvailable, "allconfigavailable": input.AllConfigAvailable}
		if input.NewPassword != nil && *input.NewPassword != "" {
			var reset bool
			if err := tx.Table("settings").Select("passwordreset").Where("customerid = ?", user.CustomerID).Limit(1).Scan(&reset).Error; err != nil {
				return err
			}
			if err := legacySetPasswordColumns(values, *input.NewPassword, reset); err != nil {
				return err
			}
		}
		id := input.ID
		if id == 0 {
			values["customerid"] = user.CustomerID
			id, err = insertLegacyRow(tx, "users", values)
			if err != nil {
				return err
			}
		} else if err := tx.Table("users").Where("id = ? AND customerid = ?", id, user.CustomerID).Updates(values).Error; err != nil {
			return err
		}
		if input.AllDevicesAvailable {
			input.Groups = nil
		}
		if input.AllConfigAvailable {
			input.Configurations = nil
		}
		if err := replaceLegacyAccountAccess(tx, id, user.CustomerID, "userdevicegroupsaccess", "groupid", "groups", input.Groups); err != nil {
			return err
		}
		if err := replaceLegacyAccountAccess(tx, id, user.CustomerID, "userconfigurationaccess", "configurationid", "configurations", input.Configurations); err != nil {
			return err
		}
		return auditLegacyConsoleMutation(c, tx, user, "update.user", gin.H{"id": id, "login": input.Login, "roleId": role.ID})
	})
	writeLegacyAction(c, err, "legacy-user-write")
}

func replaceLegacyAccountAccess(tx *gorm.DB, id, customerID int, relation, column, table string, items []legacyNamedItem) error {
	if err := tx.Exec("DELETE FROM "+relation+" WHERE userid = ?", id).Error; err != nil {
		return err
	}
	seen := map[int]bool{}
	for _, item := range items {
		if seen[item.ID] {
			continue
		}
		seen[item.ID] = true
		result := tx.Exec("INSERT INTO "+relation+" (userid, "+column+") SELECT ?, id FROM "+table+
			" WHERE id = ? AND customerid = ? ON CONFLICT DO NOTHING", id, item.ID, customerID)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return errLegacyConsoleScope
		}
	}
	return nil
}

func legacySetPasswordColumns(values map[string]any, password string, reset bool) error {
	token, err := auth.GenerateAuthToken()
	if err != nil {
		return err
	}
	values["password"] = auth.HashPasswordFromMD5(password)
	values["authtoken"] = token
	values["passwordreset"] = reset
	values["passwordresettoken"] = nil
	values["twofactorsecret"] = nil
	values["twofactoraccepted"] = false
	if reset {
		token, err := auth.GenerateAuthToken()
		if err != nil {
			return err
		}
		values["passwordresettoken"] = token
	}
	return nil
}

func LegacySaveUserDetails(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	var input legacyAccountWrite
	if !decodeLegacyJSON(c, &input) {
		return
	}
	if input.ID != user.ID {
		androidSyncResponse(c, "error.permission.denied")
		return
	}
	email := ""
	if input.Email != nil && strings.TrimSpace(*input.Email) != "" {
		email = *input.Email
	}
	var profile legacyCurrentUserRow
	err := database.Transaction(func(tx *gorm.DB) error {
		if err := lockLegacyAccountNames(tx); err != nil {
			return err
		}
		if err := checkLegacyAccountName(tx, input.ID, "email", email); err != nil {
			return err
		}
		if err := tx.Table("users").Where("id = ? AND customerid = ?", user.ID, user.CustomerID).
			Updates(map[string]any{"name": input.Name, "email": email}).Error; err != nil {
			return err
		}
		return legacyCurrentUserQuery(tx).Where("u.id = ?", user.ID).Take(&profile).Error
	})
	if err != nil {
		writeLegacyAction(c, err, "legacy-user-details-write")
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "OK", "message": "success.operation.completed", "data": profile.response()})
}

func LegacyDeleteUser(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	id, ok := parseLegacyRouteID(c, "id")
	if !ok {
		return
	}
	if id == user.ID {
		androidSyncResponse(c, "Can't remove self")
		return
	}
	err := database.Transaction(func(tx *gorm.DB) error {
		result := tx.Exec("DELETE FROM users WHERE id = ? AND customerid = ? AND userroleid IN (SELECT id FROM userroles WHERE NOT superadmin)", id, user.CustomerID)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		return auditLegacyConsoleMutation(c, tx, user, "remove.user", gin.H{"id": id})
	})
	legacyPublicResult(c, err, "legacy-user-delete")
}

func LegacySuperAdminPassword(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	if !user.SuperAdmin {
		androidSyncResponse(c, "error.permission.denied")
		return
	}
	var input struct {
		ID            int
		NewPassword   string
		PasswordReset bool
	}
	if !decodeLegacyJSON(c, &input) {
		return
	}
	if input.ID <= 0 || input.NewPassword == "" {
		androidSyncResponse(c, "error.password.empty")
		return
	}
	values := map[string]any{}
	if err := legacySetPasswordColumns(values, input.NewPassword, input.PasswordReset); err != nil {
		legacyPublicResult(c, err, "legacy-superadmin-password")
		return
	}
	result := database.Table("users").Where("id = ?", input.ID).Updates(values)
	if result.Error != nil || result.RowsAffected == 0 {
		legacyPublicResult(c, result.Error, "legacy-superadmin-password")
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "OK", "message": "success.operation.completed", "data": nil})
}

func LegacySaveRole(orgAdminRoleID int) func(*gin.Context, *gorm.DB, legacyConsoleAccount) {
	return func(c *gin.Context, database *gorm.DB, _ legacyConsoleAccount) {
		var role legacyConsoleRole
		if !decodeLegacyJSON(c, &role) {
			return
		}
		if role.ID < 0 || role.ID == orgAdminRoleID || role.SuperAdmin || strings.TrimSpace(role.Name) == "" {
			androidSyncResponse(c, "error.permission.denied")
			return
		}
		err := database.Transaction(func(tx *gorm.DB) error {
			if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext('hmdm.legacy.role.names'))").Error; err != nil {
				return err
			}
			var duplicate int64
			if err := tx.Table("userroles").Where("id <> ? AND name = ?", role.ID, role.Name).Count(&duplicate).Error; err != nil {
				return err
			}
			if duplicate != 0 {
				return legacyRejection("error.duplicate.role")
			}
			if role.ID == 0 {
				if err := tx.Raw("INSERT INTO userroles (name, superadmin) VALUES (?, false) RETURNING id", role.Name).Row().Scan(&role.ID); err != nil {
					return err
				}
			} else {
				result := tx.Exec("UPDATE userroles SET name = ? WHERE id = ? AND NOT superadmin", role.Name, role.ID)
				if result.Error != nil {
					return result.Error
				}
				if result.RowsAffected == 0 {
					return errLegacyConsoleScope
				}
				if err := tx.Exec("DELETE FROM userrolepermissions WHERE roleid = ?", role.ID).Error; err != nil {
					return err
				}
			}
			for _, permission := range role.Permissions {
				result := tx.Exec("INSERT INTO userrolepermissions (roleid, permissionid) SELECT ?, id FROM permissions WHERE id = ? AND NOT superadmin ON CONFLICT DO NOTHING", role.ID, permission.ID)
				if result.Error != nil {
					return result.Error
				}
			}
			return nil
		})
		writeLegacyAction(c, err, "legacy-role-write")
	}
}

func LegacyDeleteRole(orgAdminRoleID int) func(*gin.Context, *gorm.DB, legacyConsoleAccount) {
	return func(c *gin.Context, database *gorm.DB, _ legacyConsoleAccount) {
		id, ok := parseLegacyRouteID(c, "id")
		if !ok {
			return
		}
		if id == orgAdminRoleID {
			androidSyncResponse(c, "error.permission.denied")
			return
		}
		err := database.Exec("DELETE FROM userroles WHERE id = ? AND NOT superadmin", id).Error
		legacyPublicResult(c, err, "legacy-role-delete")
	}
}
