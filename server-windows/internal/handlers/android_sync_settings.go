package handlers

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

type androidSyncApplicationSetting struct {
	PackageID  string  `json:"packageId"`
	Name       string  `json:"name"`
	Type       int     `json:"type"`
	Value      *string `json:"value"`
	Readonly   bool    `json:"readonly"`
	LastUpdate int64   `json:"lastUpdate"`
}

type androidDeviceApplicationSetting struct {
	DeviceID      int     `gorm:"column:extrefid"`
	ApplicationID int     `gorm:"column:applicationid"`
	Name          string  `gorm:"column:name"`
	Type          string  `gorm:"column:type"`
	Value         *string `gorm:"column:value"`
	Readonly      bool    `gorm:"column:readonly"`
	LastUpdate    int64   `gorm:"column:lastupdate"`
	Comment       *string `gorm:"column:comment"`
	Variable      bool    `gorm:"column:variable"`
}

// AndroidSyncApplicationSettings merges application settings sent by legacy devices.
func AndroidSyncApplicationSettings(c *gin.Context) {
	var incoming []*androidSyncApplicationSetting
	if err := json.NewDecoder(c.Request.Body).Decode(&incoming); err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	if incoming == nil || db.DB == nil {
		androidSyncResponse(c, "error.internal.server")
		return
	}

	number := c.Param("deviceId")
	database := db.DB.WithContext(c.Request.Context()).Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
	if err := database.Transaction(func(tx *gorm.DB) error {
		return mergeAndroidApplicationSettings(tx, number, incoming)
	}); err != nil {
		message := "error.notfound.device"
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			log.Printf("[android-sync-settings] save failed (%T)", err)
			message = "error.internal.server"
		}
		androidSyncResponse(c, message)
		return
	}
	androidSyncResponse(c, "")
}

func mergeAndroidApplicationSettings(tx *gorm.DB, number string, incoming []*androidSyncApplicationSetting) error {
	var device struct {
		ID         int
		CustomerID int `gorm:"column:customerid"`
	}
	if err := tx.Table("devices").Select("id, customerid").Where("number = ?", number).
		Clauses(clause.Locking{Strength: "UPDATE"}).Take(&device).Error; err != nil {
		return err
	}

	const table = "deviceapplicationsettings"
	var stored []struct {
		Setting   androidDeviceApplicationSetting `gorm:"embedded"`
		PackageID string                          `gorm:"column:pkg"`
	}
	if err := tx.Table(table+" s").Select("s.*, a.pkg").
		Joins("JOIN applications a ON a.id = s.applicationid").Where("s.extrefid = ?", device.ID).
		Order("s.id").Scan(&stored).Error; err != nil {
		return err
	}

	type settingKey struct{ pkg, name string }
	merged := make(map[settingKey]androidDeviceApplicationSetting, len(stored))
	for _, setting := range stored {
		key := settingKey{setting.PackageID, setting.Setting.Name}
		if _, exists := merged[key]; !exists {
			merged[key] = setting.Setting
		}
	}

	// Match the Java application list. A device can resolve apps in its own
	// tenant and common apps in the master tenant.
	var apps []struct {
		ID  int
		Pkg string
	}
	if err := tx.Raw(`
		SELECT DISTINCT ON (a.pkg) a.id, a.pkg
		FROM applications a
		JOIN applicationversions v ON v.applicationid = a.id
		JOIN customers c ON c.id = a.customerid
		WHERE a.customerid = ? OR (c.master AND NOT EXISTS (
			SELECT 1 FROM applications own
			JOIN applicationversions ownv ON ownv.applicationid = own.id
			WHERE own.customerid = ? AND own.pkg = a.pkg AND ownv.version = v.version
		))
		ORDER BY a.pkg, a.name, a.id`, device.CustomerID, device.CustomerID).Scan(&apps).Error; err != nil {
		return err
	}
	appIDs := make(map[string]int, len(apps))
	for _, app := range apps {
		appIDs[app.Pkg] = app.ID
	}

	seen := make(map[settingKey]bool, len(incoming))
	for _, item := range incoming {
		if item == nil {
			return errors.New("null Android application setting")
		}
		// Java String.trim treats only characters up to U+0020 as whitespace.
		if item.Value == nil || strings.TrimFunc(*item.Value, func(r rune) bool { return r <= ' ' }) == "" {
			continue
		}
		key := settingKey{item.PackageID, item.Name}
		if seen[key] {
			continue
		}
		seen[key] = true
		old, exists := merged[key]
		if exists && item.LastUpdate < old.LastUpdate {
			continue
		}
		appID := appIDs[item.PackageID]
		if appID == 0 {
			delete(merged, key)
			continue
		}
		kind := "STRING"
		switch item.Type {
		case 2:
			kind = "INTEGER"
		case 3:
			kind = "BOOLEAN"
		}
		merged[key] = androidDeviceApplicationSetting{
			DeviceID: device.ID, ApplicationID: appID, Name: item.Name, Type: kind,
			Value: item.Value, Readonly: item.Readonly, LastUpdate: item.LastUpdate,
		}
	}

	if err := tx.Table(table).Where("extrefid = ?", device.ID).Delete(&androidDeviceApplicationSetting{}).Error; err != nil {
		return err
	}
	settings := make([]androidDeviceApplicationSetting, 0, len(merged))
	for _, setting := range merged {
		settings = append(settings, setting)
	}
	if len(settings) != 0 {
		return tx.Table(table).CreateInBatches(&settings, 100).Error
	}
	return nil
}
