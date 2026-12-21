package handlers

import (
	"database/sql"
	"errors"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var (
	errLegacyDuplicateGroup = errors.New("duplicate group")
	errLegacyNonemptyGroup  = errors.New("nonempty group")
)

func LegacySaveGroup(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	var group legacyGroupSearchRow
	if !decodeLegacyJSON(c, &group) {
		return
	}
	group.CustomerID = user.CustomerID
	err := database.Transaction(func(tx *gorm.DB) error {
		if err := lockLegacyCustomer(tx, user.CustomerID); err != nil {
			return err
		}
		var duplicate bool
		err := tx.Raw("SELECT EXISTS (SELECT 1 FROM groups WHERE customerid = ? AND LOWER(name) = LOWER(?) AND id <> ?)",
			user.CustomerID, group.Name, group.ID).Scan(&duplicate).Error
		if err != nil {
			return err
		}
		if duplicate {
			return errLegacyDuplicateGroup
		}
		if group.ID == 0 {
			err = tx.Raw("INSERT INTO groups (name, customerid) VALUES (?, ?) RETURNING id", group.Name, user.CustomerID).Row().Scan(&group.ID)
			if err != nil {
				return err
			}
			err = tx.Exec(`INSERT INTO userdevicegroupsaccess (userid, groupid)
				SELECT id, ? FROM users WHERE id = ? AND NOT alldevicesavailable`, group.ID, user.ID).Error
			if err != nil {
				return err
			}
		} else {
			result := tx.Exec("UPDATE groups SET name = ? WHERE id IN (?)", group.Name, legacyGroupSearchQuery(tx, user, "").
				Select("g.id").Where("g.id = ?", group.ID))
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				return errLegacyConsoleScope
			}
		}
		return auditLegacyConsoleMutation(c, tx, user, "update.group", group)
	})
	if errors.Is(err, errLegacyDuplicateGroup) {
		androidSyncResponse(c, "error.duplicate.group")
		return
	}
	writeLegacyConsoleMutation(c, err, "legacy-save-group")
}

func LegacyRemoveGroup(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	id, ok := parseLegacyRouteID(c, "id")
	if !ok {
		return
	}
	err := database.Transaction(func(tx *gorm.DB) error {
		var lockedID int
		err := tx.Raw(`SELECT id FROM groups WHERE id IN (?) FOR UPDATE`,
			legacyGroupSearchQuery(tx, user, "").Select("g.id").Where("g.id = ?", id)).Row().Scan(&lockedID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		var used bool
		if err := tx.Raw("SELECT EXISTS (SELECT 1 FROM devicegroups WHERE groupid = ?)", id).Scan(&used).Error; err != nil {
			return err
		}
		if used {
			return errLegacyNonemptyGroup
		}
		if err := tx.Exec("DELETE FROM groups WHERE id = ? AND customerid = ?", id, user.CustomerID).Error; err != nil {
			return err
		}
		return auditLegacyConsoleMutation(c, tx, user, "remove.group", gin.H{"id": id})
	})
	if errors.Is(err, errLegacyNonemptyGroup) {
		androidSyncResponse(c, "error.notempty.group")
		return
	}
	writeLegacyConsoleMutation(c, err, "legacy-remove-group")
}

func LegacySaveIcon(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	var icon legacyIconSearchRow
	if !decodeLegacyJSON(c, &icon) {
		return
	}
	icon.CustomerID = user.CustomerID
	err := database.Transaction(func(tx *gorm.DB) error {
		var exists bool
		err := tx.Raw("SELECT EXISTS (SELECT 1 FROM uploadedfiles WHERE id = ? AND customerid = ?)", icon.FileID, user.CustomerID).Scan(&exists).Error
		if err != nil {
			return err
		}
		if !exists {
			return errLegacyConsoleScope
		}
		if icon.ID == 0 {
			icon.FileName = nil
			return tx.Raw("INSERT INTO icons (customerid, name, fileid) VALUES (?, ?, ?) RETURNING id",
				user.CustomerID, icon.Name, icon.FileID).Row().Scan(&icon.ID)
		}
		result := tx.Exec("UPDATE icons SET name = ?, fileid = ? WHERE id = ? AND customerid = ?", icon.Name, icon.FileID, icon.ID, user.CustomerID)
		if result.Error == nil && result.RowsAffected == 0 {
			return errLegacyConsoleScope
		}
		return result.Error
	})
	if err != nil {
		writeLegacyConsoleMutation(c, err, "legacy-save-icon")
		return
	}
	legacyPublicData(c, icon)
}

func LegacyRemoveIcon(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	id, ok := parseLegacyRouteID(c, "id")
	if !ok {
		return
	}
	err := database.Exec("DELETE FROM icons WHERE id = ? AND customerid = ?", id, user.CustomerID).Error
	legacyPublicResult(c, err, "legacy-remove-icon")
}

func LegacyValidateApplication(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	var application struct {
		ID   int
		Name *string
		Pkg  *string
	}
	if !decodeLegacyJSON(c, &application) {
		return
	}
	if application.Name != nil {
		var duplicate bool
		err := database.Raw(`SELECT EXISTS (SELECT 1 FROM applications a JOIN customers owner ON owner.id = a.customerid
			JOIN applicationversions v ON v.id = a.latestversion AND v.applicationid = a.id
			WHERE a.id <> ? AND (a.customerid = ? OR owner.master) AND a.name ILIKE ?
			AND LOWER(a.pkg) IS DISTINCT FROM LOWER(?))`, application.ID, user.CustomerID, *application.Name, application.Pkg).Scan(&duplicate).Error
		if err != nil {
			legacyPublicResult(c, err, "legacy-validate-application")
			return
		}
		if duplicate {
			androidSyncResponse(c, "error.app.name.exists")
			return
		}
	}
	query := legacyApplicationCatalog(database).
		Where("a.id <> ? AND (a.customerid = ? OR owner.master) AND a.pkg = ?", application.ID, user.CustomerID, application.Pkg).
		Order("a.id")
	legacyApplicationRows(c, query, false)
}
