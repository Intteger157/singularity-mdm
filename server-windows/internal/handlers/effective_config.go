package handlers

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type profileAssignmentEntry struct {
	Profile models.WindowsConfigProfile
	Source  string
}

// GetDeviceEffectiveConfig returns the merged effective policy payload for a device.
func (h *WindowsHandler) GetDeviceEffectiveConfig(c *gin.Context) {
	hardwareID := strings.TrimSpace(c.Param("hardwareId"))
	if hardwareID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing hardware id"})
		return
	}

	var device models.WindowsDevice
	if err := db.DB.Where("hardware_id = ?", hardwareID).First(&device).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "device not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to lookup device"})
		return
	}

	includeCompletedApps := queryFlagEnabled(c, "force") || queryFlagEnabled(c, "includeCompleted")

	response, err := buildEffectiveConfigForDevice(device, includeCompletedApps)
	if err != nil {
		log.Printf("[effective-config] build failed: hardware_id=%q err=%v", hardwareID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to build effective configuration"})
		return
	}

	if includeCompletedApps {
		log.Printf(
			"[effective-config] recheck requested: hardware_id=%q required_apps=%d (completed apps included)",
			hardwareID,
			len(response.RequiredApps),
		)
	}

	if len(response.AppliedProfiles) == 0 && len(response.AssignedAppIDs) == 0 && len(response.FileDeployments) == 0 {
		c.Status(http.StatusNoContent)
		return
	}

	c.JSON(http.StatusOK, response)
}

// queryFlagEnabled reports whether a boolean-ish query parameter is set to a truthy value.
func queryFlagEnabled(c *gin.Context, name string) bool {
	raw, ok := c.GetQuery(name)
	if !ok {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func buildEffectiveConfig(device models.WindowsDevice) (models.EffectiveConfigResponse, error) {
	return buildEffectiveConfigForDevice(device, false)
}

// buildEffectiveConfigForDevice merges assigned profiles and apps. When
// includeCompletedApps is set, apps already reported as terminal (Success,
// Skipped, Failed, ...) stay in the payload so the agent can re-evaluate the
// real machine state, e.g. after an app was uninstalled locally.
func buildEffectiveConfigForDevice(device models.WindowsDevice, includeCompletedApps bool) (models.EffectiveConfigResponse, error) {
	groupEntries, err := loadGroupAssignedProfiles(device.GroupID)
	if err != nil {
		return models.EffectiveConfigResponse{}, err
	}

	directEntries, err := loadDirectAssignedProfiles(device.ID)
	if err != nil {
		return models.EffectiveConfigResponse{}, err
	}

	groupPayloads := make([]models.WindowsConfigProfilePayload, 0, len(groupEntries))
	applied := make([]models.AppliedProfileSource, 0, len(groupEntries)+len(directEntries))

	for _, entry := range groupEntries {
		payload, decodeErr := models.DecodeConfigProfilePayload(entry.Profile.Payload)
		if decodeErr != nil {
			return models.EffectiveConfigResponse{}, decodeErr
		}
		groupPayloads = append(groupPayloads, payload)
		applied = append(applied, models.AppliedProfileSource{
			ProfileID:   entry.Profile.ID,
			ProfileName: entry.Profile.Name,
			Source:      entry.Source,
			UpdatedAt:   entry.Profile.UpdatedAt,
		})
	}

	directPayloads := make([]models.WindowsConfigProfilePayload, 0, len(directEntries))
	for _, entry := range directEntries {
		payload, decodeErr := models.DecodeConfigProfilePayload(entry.Profile.Payload)
		if decodeErr != nil {
			return models.EffectiveConfigResponse{}, decodeErr
		}
		directPayloads = append(directPayloads, payload)
		applied = append(applied, models.AppliedProfileSource{
			ProfileID:   entry.Profile.ID,
			ProfileName: entry.Profile.Name,
			Source:      entry.Source,
			UpdatedAt:   entry.Profile.UpdatedAt,
		})
	}

	merged := models.MergeConfigPayloads(groupPayloads, directPayloads)

	loadedProfiles := profilesFromAssignmentEntries(groupEntries, directEntries)

	requiredApps, err := requiredAppsFromProfiles(loadedProfiles)
	if err != nil {
		return models.EffectiveConfigResponse{}, err
	}

	directApps, err := loadDirectAssignedApps(device.ID)
	if err != nil {
		return models.EffectiveConfigResponse{}, err
	}

	mergedApps := mergeRequiredApps(requiredApps, directApps)
	filteredApps := mergedApps
	if !includeCompletedApps {
		filteredApps, err = excludeTerminalAppStatuses(device.ID, mergedApps)
		if err != nil {
			return models.EffectiveConfigResponse{}, err
		}
	}

	fileDeployments, err := fileDeploymentsFromProfiles(loadedProfiles)
	if err != nil {
		return models.EffectiveConfigResponse{}, err
	}

	// requiredApps is a work queue. Omission from that queue does not revoke an assignment.
	assignedIDs := make([]uint, 0, len(mergedApps))
	for _, app := range mergedApps {
		assignedIDs = append(assignedIDs, app.ID)
	}
	response := models.EffectiveConfigResponse{
		AssignedAppIDs:  assignedIDs,
		Payload:         merged,
		RequiredApps:    filteredApps,
		FileDeployments: fileDeployments,
		AppliedProfiles: applied,
	}

	if len(directEntries) > 0 {
		last := directEntries[len(directEntries)-1]
		response.ProfileID = last.Profile.ID
		response.ProfileName = last.Profile.Name
		response.Source = models.AssignmentSourceDirect
	} else if len(groupEntries) > 0 {
		last := groupEntries[len(groupEntries)-1]
		response.ProfileID = last.Profile.ID
		response.ProfileName = last.Profile.Name
		response.Source = models.AssignmentSourceGroup
	}

	return response, nil
}

func loadGroupAssignedProfiles(groupID *uint) ([]profileAssignmentEntry, error) {
	if groupID == nil || *groupID == 0 {
		return nil, nil
	}

	var links []models.WindowsProfileGroup
	if err := db.DB.Where("group_id = ?", *groupID).Order("profile_id ASC").Find(&links).Error; err != nil {
		return nil, err
	}
	if len(links) == 0 {
		return nil, nil
	}

	profileIDs := make([]uint, 0, len(links))
	for _, link := range links {
		profileIDs = append(profileIDs, link.ProfileID)
	}

	profiles, err := loadActiveProfilesWithAssociations(profileIDs)
	if err != nil {
		return nil, err
	}

	entries := make([]profileAssignmentEntry, 0, len(profiles))
	for _, profile := range profiles {
		entries = append(entries, profileAssignmentEntry{
			Profile: profile,
			Source:  models.AssignmentSourceGroup,
		})
	}
	return entries, nil
}

func loadDirectAssignedProfiles(deviceID uint) ([]profileAssignmentEntry, error) {
	var links []models.WindowsProfileDevice
	if err := db.DB.Where("device_id = ?", deviceID).Order("profile_id ASC").Find(&links).Error; err != nil {
		return nil, err
	}
	if len(links) == 0 {
		return nil, nil
	}

	profileIDs := make([]uint, 0, len(links))
	for _, link := range links {
		profileIDs = append(profileIDs, link.ProfileID)
	}

	profiles, err := loadActiveProfilesWithAssociations(profileIDs)
	if err != nil {
		return nil, err
	}

	entries := make([]profileAssignmentEntry, 0, len(profiles))
	for _, profile := range profiles {
		entries = append(entries, profileAssignmentEntry{
			Profile: profile,
			Source:  models.AssignmentSourceDirect,
		})
	}
	return entries, nil
}

func loadActiveProfilesWithAssociations(profileIDs []uint) ([]models.WindowsConfigProfile, error) {
	if len(profileIDs) == 0 {
		return nil, nil
	}

	var profiles []models.WindowsConfigProfile
	if err := db.DB.
		Preload("RequiredApps", func(tx *gorm.DB) *gorm.DB {
			return tx.Order("profile_id ASC, app_id ASC")
		}).
		Preload("FileDeploymentRules", func(tx *gorm.DB) *gorm.DB {
			return tx.Order("profile_id ASC, id ASC")
		}).
		Where("id IN ? AND is_active = ?", profileIDs, true).
		Order("id ASC").
		Find(&profiles).Error; err != nil {
		return nil, err
	}
	return profiles, nil
}

func profilesFromAssignmentEntries(groups, directs []profileAssignmentEntry) []models.WindowsConfigProfile {
	profiles := make([]models.WindowsConfigProfile, 0, len(groups)+len(directs))
	directIDs := make(map[uint]bool, len(directs))
	for _, entry := range directs {
		directIDs[entry.Profile.ID] = true
	}
	for _, entry := range groups {
		if !directIDs[entry.Profile.ID] {
			profiles = append(profiles, entry.Profile)
		}
	}
	for _, entry := range directs {
		profiles = append(profiles, entry.Profile)
	}
	return profiles
}

func requiredAppsFromProfiles(profiles []models.WindowsConfigProfile) ([]models.RequiredApp, error) {
	if len(profiles) == 0 {
		return nil, nil
	}

	links := make([]models.ProfileApp, 0)
	for _, profile := range profiles {
		links = append(links, profile.RequiredApps...)
	}
	if len(links) == 0 {
		return nil, nil
	}

	return profileAppLinksToRequiredApps(links)
}

func loadDirectAssignedApps(deviceID uint) ([]models.RequiredApp, error) {
	var links []models.WindowsDeviceApp
	if err := db.DB.Where("device_id = ?", deviceID).Order("app_id ASC").Find(&links).Error; err != nil {
		return nil, err
	}
	if len(links) == 0 {
		return nil, nil
	}

	required := make([]models.RequiredApp, 0, len(links))
	for _, link := range links {
		version, app, err := resolveApplicationVersion(link.AppID, link.VersionID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				continue
			}
			return nil, err
		}
		required = append(required, applicationVersionToRequiredApp(app, version))
	}
	return required, nil
}

func profileAppLinksToRequiredApps(links []models.ProfileApp) ([]models.RequiredApp, error) {
	// Profiles arrive group first, then direct, in ascending ID order.
	last := make(map[uint]int, len(links))
	for i, link := range links {
		last[link.AppID] = i
	}
	required := make([]models.RequiredApp, 0, len(last))
	for i, link := range links {
		if last[link.AppID] != i {
			continue
		}

		version, app, err := resolveApplicationVersion(link.AppID, link.VersionID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				continue
			}
			return nil, err
		}
		required = append(required, applicationVersionToRequiredApp(app, version))
	}
	return required, nil
}

func mergeRequiredApps(lists ...[]models.RequiredApp) []models.RequiredApp {
	seen := make(map[uint]int)
	merged := make([]models.RequiredApp, 0)
	for _, list := range lists {
		for _, app := range list {
			if i, ok := seen[app.ID]; ok {
				merged[i] = app
				continue
			}
			seen[app.ID] = len(merged)
			merged = append(merged, app)
		}
	}
	return merged
}

func excludeTerminalAppStatuses(deviceID uint, apps []models.RequiredApp) ([]models.RequiredApp, error) {
	if len(apps) == 0 {
		return apps, nil
	}

	appIDs := make([]uint, 0, len(apps))
	appByID := make(map[uint]models.RequiredApp, len(apps))
	for _, app := range apps {
		appIDs = append(appIDs, app.ID)
		appByID[app.ID] = app
	}

	var statuses []models.DeviceAppStatus
	if err := db.DB.
		Where(
			"device_id = ? AND app_id IN ? AND status IN ?",
			deviceID,
			appIDs,
			[]string{models.AppStatusSuccess, models.AppStatusSkipped, models.AppStatusFailed, models.AppStatusCanceled, models.AppStatusTimeout},
		).
		Find(&statuses).Error; err != nil {
		return nil, err
	}
	if len(statuses) == 0 {
		return apps, nil
	}

	terminal := make(map[uint]struct{}, len(statuses))
	for _, status := range statuses {
		if shouldExcludeRequiredApp(appByID[status.AppID], status) {
			terminal[status.AppID] = struct{}{}
		}
	}

	filtered := make([]models.RequiredApp, 0, len(apps))
	for _, app := range apps {
		if _, skip := terminal[app.ID]; skip {
			continue
		}
		filtered = append(filtered, app)
	}
	return filtered, nil
}

func shouldExcludeRequiredApp(app models.RequiredApp, status models.DeviceAppStatus) bool {
	switch status.Status {
	case models.AppStatusSuccess, models.AppStatusSkipped:
		if status.AttemptedCatalogUpdatedAt == nil {
			return false
		}
		if app.ID == 0 {
			return true
		}
		return app.UpdatedAt.Equal(*status.AttemptedCatalogUpdatedAt)
	case models.AppStatusCanceled, models.AppStatusTimeout, models.AppStatusFailed:
		if status.AttemptedCatalogUpdatedAt == nil {
			return true
		}
		if app.ID == 0 {
			return true
		}
		return app.UpdatedAt.Equal(*status.AttemptedCatalogUpdatedAt)
	default:
		return false
	}
}

func loadMergedRequiredApps(device models.WindowsDevice) ([]models.RequiredApp, error) {
	groupEntries, err := loadGroupAssignedProfiles(device.GroupID)
	if err != nil {
		return nil, err
	}

	directEntries, err := loadDirectAssignedProfiles(device.ID)
	if err != nil {
		return nil, err
	}

	requiredApps, err := requiredAppsFromProfiles(profilesFromAssignmentEntries(groupEntries, directEntries))
	if err != nil {
		return nil, err
	}

	directApps, err := loadDirectAssignedApps(device.ID)
	if err != nil {
		return nil, err
	}

	return mergeRequiredApps(requiredApps, directApps), nil
}

func excludeSuccessfulDirectApps(deviceID uint, apps []models.RequiredApp) ([]models.RequiredApp, error) {
	return excludeTerminalAppStatuses(deviceID, apps)
}
