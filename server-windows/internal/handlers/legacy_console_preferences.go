package handlers

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type legacyConsolePermission struct {
	ID          int     `json:"id"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	SuperAdmin  bool    `json:"superAdmin" gorm:"column:superadmin"`
}

type legacyConsoleRole struct {
	ID          int                       `json:"id"`
	Name        string                    `json:"name"`
	Description *string                   `json:"description"`
	SuperAdmin  bool                      `json:"superAdmin" gorm:"column:superadmin"`
	Permissions []legacyConsolePermission `json:"permissions" gorm:"-"`
}

type legacyConsoleRolePermissionRow struct {
	Role                 legacyConsoleRole `gorm:"embedded"`
	PermissionID         *int              `gorm:"column:permissionid"`
	PermissionName       string            `gorm:"column:permissionname"`
	PermissionSuperAdmin bool              `gorm:"column:permissionsuperadmin"`
}

// LegacyRoleManagement follows the Java distinction between single-tenant and hosted installs.
func LegacyRoleManagement(orgAdminRoleID int, handler func(*gin.Context, *gorm.DB, legacyConsoleAccount)) func(*gin.Context, *gorm.DB, legacyConsoleAccount) {
	return func(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
		if !user.SuperAdmin {
			if orgAdminRoleID <= 0 || user.RoleID != orgAdminRoleID {
				androidSyncResponse(c, "error.permission.denied")
				return
			}
			var multiTenant bool
			if err := database.Raw("SELECT EXISTS (SELECT 1 FROM customers WHERE id > 1)").Scan(&multiTenant).Error; err != nil {
				legacyPublicResult(c, err, "legacy-role-management")
				return
			}
			if multiTenant {
				androidSyncResponse(c, "error.permission.denied")
				return
			}
		}
		handler(c, database, user)
	}
}

func LegacyRolePermissions(c *gin.Context, database *gorm.DB, _ legacyConsoleAccount) {
	query := database.Table("permissions").Select("id, name").Where("NOT superadmin").Order("id")
	writeLegacyLookupRows[legacyConsolePermission](c, query, "legacy-role-permissions")
}

func LegacyManagedRoles(orgAdminRoleID int) func(*gin.Context, *gorm.DB, legacyConsoleAccount) {
	return func(c *gin.Context, database *gorm.DB, _ legacyConsoleAccount) {
		legacyConsoleRoles(c, database, "NOT r.superadmin AND r.id <> ?", orgAdminRoleID)
	}
}

func LegacyAssignableRoles(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	legacyConsoleRoles(c, database, "(NOT r.superadmin OR ?)", user.SuperAdmin)
}

func legacyConsoleRoles(c *gin.Context, database *gorm.DB, filter string, value any) {
	var rows []legacyConsoleRolePermissionRow
	err := database.Table("userroles r").Where(filter, value).
		Joins("LEFT JOIN userrolepermissions urp ON urp.roleid = r.id").
		Joins("LEFT JOIN permissions p ON p.id = urp.permissionid").
		Select(`r.id, r.name, r.superadmin, p.id AS permissionid, p.name AS permissionname,
			p.superadmin AS permissionsuperadmin`).Order("r.id, p.id").Find(&rows).Error
	if err != nil {
		legacyPublicResult(c, err, "legacy-console-roles")
		return
	}
	roles := make([]legacyConsoleRole, 0)
	for _, row := range rows {
		if len(roles) == 0 || roles[len(roles)-1].ID != row.Role.ID {
			role := row.Role
			role.Permissions = []legacyConsolePermission{}
			roles = append(roles, role)
		}
		if row.PermissionID != nil {
			role := &roles[len(roles)-1]
			role.Permissions = append(role.Permissions, legacyConsolePermission{
				ID: *row.PermissionID, Name: row.PermissionName, SuperAdmin: row.PermissionSuperAdmin,
			})
		}
	}
	legacyPublicData(c, roles)
}

type legacyConsoleRoleSettings struct {
	ID                                     *int  `json:"id"`
	CustomerID                             int   `json:"customerId" gorm:"column:customerid"`
	RoleID                                 int   `json:"roleId" gorm:"column:roleid"`
	ColumnDisplayedDeviceStatus            *bool `json:"columnDisplayedDeviceStatus" gorm:"column:columndisplayeddevicestatus"`
	ColumnDisplayedDeviceDate              *bool `json:"columnDisplayedDeviceDate" gorm:"column:columndisplayeddevicedate"`
	ColumnDisplayedDeviceNumber            *bool `json:"columnDisplayedDeviceNumber" gorm:"column:columndisplayeddevicenumber"`
	ColumnDisplayedDeviceModel             *bool `json:"columnDisplayedDeviceModel" gorm:"column:columndisplayeddevicemodel"`
	ColumnDisplayedDevicePermissionsStatus *bool `json:"columnDisplayedDevicePermissionsStatus" gorm:"column:columndisplayeddevicepermissionsstatus"`
	ColumnDisplayedDeviceAppInstallStatus  *bool `json:"columnDisplayedDeviceAppInstallStatus" gorm:"column:columndisplayeddeviceappinstallstatus"`
	ColumnDisplayedDeviceFilesStatus       *bool `json:"columnDisplayedDeviceFilesStatus" gorm:"column:columndisplayeddevicefilesstatus"`
	ColumnDisplayedDeviceConfiguration     *bool `json:"columnDisplayedDeviceConfiguration" gorm:"column:columndisplayeddeviceconfiguration"`
	ColumnDisplayedDeviceImei              *bool `json:"columnDisplayedDeviceImei" gorm:"column:columndisplayeddeviceimei"`
	ColumnDisplayedDevicePhone             *bool `json:"columnDisplayedDevicePhone" gorm:"column:columndisplayeddevicephone"`
	ColumnDisplayedDeviceDesc              *bool `json:"columnDisplayedDeviceDesc" gorm:"column:columndisplayeddevicedesc"`
	ColumnDisplayedDeviceGroup             *bool `json:"columnDisplayedDeviceGroup" gorm:"column:columndisplayeddevicegroup"`
	ColumnDisplayedLauncherVersion         *bool `json:"columnDisplayedLauncherVersion" gorm:"column:columndisplayedlauncherversion"`
	ColumnDisplayedBatteryLevel            *bool `json:"columnDisplayedBatteryLevel" gorm:"column:columndisplayedbatterylevel"`
	ColumnDisplayedDefaultLauncher         *bool `json:"columnDisplayedDefaultLauncher" gorm:"column:columndisplayeddefaultlauncher"`
	ColumnDisplayedMdmMode                 *bool `json:"columnDisplayedMdmMode" gorm:"column:columndisplayedmdmmode"`
	ColumnDisplayedKioskMode               *bool `json:"columnDisplayedKioskMode" gorm:"column:columndisplayedkioskmode"`
	ColumnDisplayedAndroidVersion          *bool `json:"columnDisplayedAndroidVersion" gorm:"column:columndisplayedandroidversion"`
	ColumnDisplayedEnrollmentDate          *bool `json:"columnDisplayedEnrollmentDate" gorm:"column:columndisplayedenrollmentdate"`
	ColumnDisplayedSerial                  *bool `json:"columnDisplayedSerial" gorm:"column:columndisplayedserial"`
	ColumnDisplayedPublicIp                *bool `json:"columnDisplayedPublicIp" gorm:"column:columndisplayedpublicip"`
	ColumnDisplayedCustom1                 *bool `json:"columnDisplayedCustom1" gorm:"column:columndisplayedcustom1"`
	ColumnDisplayedCustom2                 *bool `json:"columnDisplayedCustom2" gorm:"column:columndisplayedcustom2"`
	ColumnDisplayedCustom3                 *bool `json:"columnDisplayedCustom3" gorm:"column:columndisplayedcustom3"`
}

func LegacyRoleSettings(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	roleID, ok := parseLegacyRouteID(c, "roleId")
	if !ok {
		return
	}
	var settings legacyConsoleRoleSettings
	err := database.Table("userrolesettings").Where("customerid = ? AND roleid = ?", user.CustomerID, roleID).
		Limit(1).Find(&settings).Error
	if err != nil {
		legacyPublicResult(c, err, "legacy-role-settings")
		return
	}

	settings.RoleID = roleID
	// MyBatis leaves the Java field initializer in place for NULL columns.
	defaultVisible := true
	for _, column := range []**bool{
		&settings.ColumnDisplayedDeviceStatus, &settings.ColumnDisplayedDeviceDate,
		&settings.ColumnDisplayedDeviceNumber, &settings.ColumnDisplayedDevicePermissionsStatus,
		&settings.ColumnDisplayedDeviceAppInstallStatus, &settings.ColumnDisplayedDeviceFilesStatus,
		&settings.ColumnDisplayedDeviceConfiguration,
	} {
		if *column == nil {
			*column = &defaultVisible
		}
	}
	legacyPublicData(c, settings)
}

func LegacyHintHistory(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	hints := make([]string, 0)
	err := database.Table("userhints").Where("userid = ?", user.ID).Order("id").Pluck("hintkey", &hints).Error
	if err != nil {
		legacyPublicResult(c, err, "legacy-hint-history")
		return
	}
	legacyPublicData(c, hints)
}

func LegacyMarkHintShown(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	key, err := legacyLookupFilter(c)
	if err != nil {
		legacyPublicResult(c, err, "legacy-mark-hint-shown")
		return
	}
	updateLegacyHintHistory(c, database, user.ID, func(tx *gorm.DB) error {
		return tx.Exec("INSERT INTO userhints (userid, hintkey) VALUES (?, ?) ON CONFLICT (userid, hintkey) DO NOTHING", user.ID, key).Error
	})
}

func LegacyEnableHints(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	updateLegacyHintHistory(c, database, user.ID, func(tx *gorm.DB) error {
		return tx.Exec("DELETE FROM userhints WHERE userid = ?", user.ID).Error
	})
}

func LegacyDisableHints(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	updateLegacyHintHistory(c, database, user.ID, func(tx *gorm.DB) error {
		if err := tx.Exec("DELETE FROM userhints WHERE userid = ?", user.ID).Error; err != nil {
			return err
		}
		return tx.Exec("INSERT INTO userhints (userid, hintkey) SELECT ?, hintkey FROM userhinttypes", user.ID).Error
	})
}

func updateLegacyHintHistory(c *gin.Context, database *gorm.DB, userID int, update func(*gorm.DB) error) {
	err := database.Transaction(func(tx *gorm.DB) error {
		// Serialize mutations of a user's hint history, including when it is empty.
		var lockedID int
		if err := tx.Raw("SELECT id FROM users WHERE id = ? FOR NO KEY UPDATE", userID).Row().Scan(&lockedID); err != nil {
			return err
		}
		return update(tx)
	})
	legacyPublicResult(c, err, "legacy-update-hint-history")
}

func LegacyCustomerPrefixUsed(c *gin.Context, database *gorm.DB, _ legacyConsoleAccount) {
	var used bool
	err := database.Raw("SELECT EXISTS (SELECT 1 FROM customers WHERE LOWER(prefix) = LOWER(?))", c.Param("prefix")).Scan(&used).Error
	if err != nil {
		legacyPublicResult(c, err, "legacy-customer-prefix")
		return
	}
	legacyPublicData(c, used)
}
