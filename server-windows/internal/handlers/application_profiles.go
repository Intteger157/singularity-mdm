package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type applicationProfile struct {
	ProfileID uint   `json:"profileId"`
	Name      string `json:"name"`
	IsActive  bool   `json:"isActive"`
	Policy    string `json:"policy"`
}

type applicationProfileChange struct {
	ProfileID uint   `json:"profileId" binding:"required"`
	Previous  string `json:"previous" binding:"required"`
	Policy    string `json:"policy" binding:"required"`
}

// Missing links and links to the latest version both have a NULL version_id.
func applicationProfiles(tx *gorm.DB, appID uint, ids []uint) ([]applicationProfile, error) {
	rows := make([]applicationProfile, 0)
	query := tx.Table("windows_config_profiles AS p").
		Select(`p.id AS profile_id, p.name, p.is_active,
			CASE WHEN a.app_id IS NULL THEN 'none'
			ELSE COALESCE(a.version_id::text, 'latest') END AS policy`).
		Joins("LEFT JOIN profile_apps a ON a.profile_id = p.id AND a.app_id = ?", appID)
	if ids != nil {
		query = query.Where("p.id IN ?", ids)
	}
	err := query.Order("p.name, p.id").Scan(&rows).Error
	return rows, err
}

func (h *WindowsHandler) GetApplicationProfiles(c *gin.Context) {
	appID, ok := parseUintParam(c.Param("id"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid app id"})
		return
	}
	if err := db.DB.Select("id").First(&models.Application{}, appID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "application not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load application"})
		return
	}
	rows, err := applicationProfiles(db.DB, appID, nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load profiles"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": rows})
}

var errAssignmentChanged = errors.New("profile assignment changed")
var errInvalidAssignment = errors.New("invalid profile or version")

// Include every floating assignment so publication can freeze its current version.
// Pinned and unassigned profiles only need to be sent when they change.
type versionProfilePlan struct {
	LatestVersionID uint                       `json:"latestVersionId"`
	Items           []applicationProfileChange `json:"items"`
}

func respondVersionPlanError(c *gin.Context, err error) bool {
	switch {
	case errors.Is(err, errAssignmentChanged):
		c.JSON(http.StatusConflict, gin.H{"error": errAssignmentChanged.Error()})
	case errors.Is(err, errInvalidAssignment):
		c.JSON(http.StatusBadRequest, gin.H{"error": errInvalidAssignment.Error()})
	default:
		return false
	}
	return true
}

// Publish only after the reviewed assignments and the new version can become
// visible together. Older consoles without a plan publish to the catalog only.
func publishApplicationVersion(version *models.ApplicationVersion, publisher string, plan *versionProfilePlan) error {
	return db.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").
			First(&models.Application{}, version.AppID).Error; err != nil {
			return err
		}
		latest, err := latestApplicationVersionTx(tx, version.AppID)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if plan == nil {
			var ids []uint
			if err := tx.Model(&models.ProfileApp{}).Where("app_id = ? AND version_id IS NULL", version.AppID).
				Pluck("profile_id", &ids).Error; err != nil {
				return err
			}
			plan = &versionProfilePlan{LatestVersionID: latest.ID}
			for _, id := range ids {
				plan.Items = append(plan.Items, applicationProfileChange{ProfileID: id, Previous: "latest", Policy: "keep"})
			}
		} else if plan.Items == nil {
			return errInvalidAssignment
		} else if plan.LatestVersionID != latest.ID {
			return errAssignmentChanged
		}
		if publisher != "" {
			if err := tx.Model(&models.Application{}).Where("id = ?", version.AppID).Update("publisher", publisher).Error; err != nil {
				return err
			}
		}
		version.UploadedAt = time.Now()
		version.UpdatedAt = version.UploadedAt
		if err := tx.Create(version).Error; err != nil {
			return err
		}
		changes := make([]applicationProfileChange, 0, len(plan.Items))
		for _, change := range plan.Items {
			// The previous console sent "latest" for untouched floating rows.
			// Only a transition from a different policy was an explicit selection.
			if change.Policy == "latest" {
				change.Policy = "new"
				if change.Previous == "latest" {
					change.Policy = "keep"
				}
			}
			switch change.Policy {
			case "new":
				change.Policy = strconv.FormatUint(uint64(version.ID), 10)
			case "keep":
				if change.Previous != "latest" || plan.LatestVersionID == 0 {
					return errInvalidAssignment
				}
				change.Policy = strconv.FormatUint(uint64(plan.LatestVersionID), 10)
			default:
				return errInvalidAssignment
			}
			changes = append(changes, change)
		}
		if len(changes) > 0 {
			if err := saveApplicationProfiles(tx, version.AppID, changes); err != nil {
				return err
			}
		}
		// All reviewed links have been checked individually. Any additional
		// floating link would send the release to an unreviewed configuration.
		var actual int64
		if err := tx.Model(&models.ProfileApp{}).Where("app_id = ? AND version_id IS NULL", version.AppID).
			Count(&actual).Error; err != nil {
			return err
		}
		if actual != 0 {
			return errAssignmentChanged
		}
		return nil
	})
}

func (h *WindowsHandler) UpdateApplicationProfiles(c *gin.Context) {
	appID, ok := parseUintParam(c.Param("id"))
	var req struct {
		Items []applicationProfileChange `json:"items" binding:"required,min=1,dive"`
	}
	if !ok || c.ShouldBindJSON(&req) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid profile assignments"})
		return
	}
	err := db.DB.Transaction(func(tx *gorm.DB) error {
		return saveApplicationProfiles(tx, appID, req.Items)
	})
	switch {
	case errors.Is(err, errAssignmentChanged):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, errInvalidAssignment), errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusBadRequest, gin.H{"error": errInvalidAssignment.Error()})
	case err != nil:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update assignments"})
	default:
		c.Status(http.StatusNoContent)
	}
}

func saveApplicationProfiles(tx *gorm.DB, appID uint, changes []applicationProfileChange) error {
	if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Select("id").First(&models.Application{}, appID).Error; err != nil {
		return err
	}
	ids := make([]uint, 0, len(changes))
	byID := make(map[uint]applicationProfileChange, len(changes))
	for _, change := range changes {
		ids = append(ids, change.ProfileID)
		byID[change.ProfileID] = change
	}
	// Lock in a consistent order, including profiles that have no link yet.
	var locked []uint
	if err := tx.Model(&models.WindowsConfigProfile{}).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN ?", ids).Order("id").Pluck("id", &locked).Error; err != nil {
		return err
	}
	if len(locked) != len(ids) {
		return errInvalidAssignment
	}
	rows, err := applicationProfiles(tx, appID, ids)
	if err != nil {
		return err
	}
	for _, row := range rows {
		change := byID[row.ProfileID]
		if change.Previous != row.Policy {
			return errAssignmentChanged
		}
		if change.Policy == row.Policy {
			continue
		}
		link := models.ProfileApp{AppID: appID, ProfileID: row.ProfileID}
		if change.Policy == "none" {
			if err := cancelPendingAppInstallsForRemovedApps(tx, row.ProfileID, []uint{appID}); err != nil {
				return err
			}
			if err := tx.Delete(&link).Error; err != nil {
				return err
			}
		} else {
			if change.Policy != "latest" {
				versionID, ok := parseUintParam(change.Policy)
				if !ok {
					return errInvalidAssignment
				}
				if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Select("id").
					Where("app_id = ?", appID).First(&models.ApplicationVersion{}, versionID).Error; err != nil {
					return err
				}
				link.VersionID = &versionID
			}
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "profile_id"}, {Name: "app_id"}},
				DoUpdates: clause.AssignmentColumns([]string{"version_id"}),
			}).Create(&link).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&models.WindowsConfigProfile{}).Where("id = ?", row.ProfileID).Update("updated_at", time.Now()).Error; err != nil {
			return err
		}
	}
	return nil
}
