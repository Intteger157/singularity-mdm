package handlers

import (
	"crypto/md5"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const legacyDeviceAccess = `(u.alldevicesavailable OR EXISTS (
	SELECT 1 FROM devicegroups dg
	JOIN userdevicegroupsaccess uga ON uga.groupid = dg.groupid AND uga.userid = u.id
	WHERE dg.deviceid = d.id
))`

func legacyDeviceScope(database *gorm.DB, user legacyConsoleAccount) *gorm.DB {
	return database.Table("devices d").Joins("JOIN users u ON u.id = ? AND u.customerid = d.customerid", user.ID).
		Where("d.customerid = ? AND "+legacyDeviceAccess, user.CustomerID)
}

type legacyDeviceReference struct {
	ID     int
	Number string
}

func legacyDeviceByNumber(database *gorm.DB, user legacyConsoleAccount, number string) (legacyDeviceReference, error) {
	var device legacyDeviceReference
	err := legacyDeviceScope(database, user).Select("d.id, d.number").Where("d.number = ?", number).Take(&device).Error
	return device, err
}

type legacyConsoleAppSetting struct {
	ID              int     `json:"id" gorm:"column:id"`
	ApplicationID   int     `json:"applicationId" gorm:"column:applicationid"`
	Name            string  `json:"name" gorm:"column:name"`
	Type            string  `json:"type" gorm:"column:type"`
	Value           *string `json:"value" gorm:"column:value"`
	Comment         *string `json:"comment" gorm:"column:comment"`
	LastUpdate      int64   `json:"lastUpdate" gorm:"column:lastupdate"`
	Readonly        bool    `json:"readonly" gorm:"column:readonly"`
	ExtRefID        int     `json:"extRefId" gorm:"column:extrefid"`
	Variable        bool    `json:"variable" gorm:"column:variable"`
	ApplicationPkg  *string `json:"applicationPkg" gorm:"column:applicationpkg"`
	ApplicationName *string `json:"applicationName" gorm:"column:applicationname"`
	ExtRefName      *string `json:"extRefName" gorm:"column:extrefname"`
}

func LegacyDeviceApplicationSettings(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	id, ok := parseLegacyRouteID(c, "id")
	if !ok {
		return
	}
	query := database.Table("deviceapplicationsettings s").Select("s.*, a.pkg AS applicationpkg, a.name AS applicationname").
		Joins("JOIN applications a ON a.id = s.applicationid").
		Joins("JOIN customers owner ON owner.id = a.customerid").
		Where("s.extrefid IN (?) AND (a.customerid = ? OR owner.master)",
			legacyDeviceScope(database, user).Select("d.id").Where("d.id = ?", id), user.CustomerID).
		Order("s.id")
	writeLegacyLookupRows[legacyConsoleAppSetting](c, query, "legacy-device-app-settings")
}

func LegacySaveDeviceApplicationSettings(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	id, ok := parseLegacyRouteID(c, "id")
	if !ok {
		return
	}
	var rows []legacyConsoleAppSetting
	if !decodeLegacyJSON(c, &rows) {
		return
	}
	err := database.Transaction(func(tx *gorm.DB) error {
		var device legacyDeviceReference
		err := legacyDeviceScope(tx, user).Select("d.id").Where("d.id = ?", id).
			Clauses(clause.Locking{Strength: "NO KEY UPDATE", Table: clause.Table{Name: "d"}}).Take(&device).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errLegacyConsoleScope
		}
		if err != nil {
			return err
		}
		if err := tx.Exec("DELETE FROM deviceapplicationsettings WHERE extrefid = ?", id).Error; err != nil {
			return err
		}
		for _, row := range rows {
			switch row.Type {
			case "STRING", "INTEGER", "BOOLEAN":
			default:
				return errors.New("unknown application setting type")
			}
			result := tx.Exec(`INSERT INTO deviceapplicationsettings (extrefid, applicationid, name, type, value, comment, readonly, lastupdate, variable)
				SELECT ?, a.id, ?, ?, ?, ?, ?, ?, ? FROM applications a JOIN customers owner ON owner.id = a.customerid
				WHERE a.id = ? AND (a.customerid = ? OR owner.master)`,
				id, row.Name, row.Type, row.Value, row.Comment, row.Readonly, row.LastUpdate, row.Variable, row.ApplicationID, user.CustomerID)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				return errLegacyConsoleScope
			}
		}
		return nil
	})
	writeLegacyConsoleMutation(c, err, "legacy-save-device-app-settings")
}

func LegacySaveDeviceDescription(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	id, ok := parseLegacyRouteID(c, "id")
	if !ok {
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 4<<20))
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	err = database.Exec("UPDATE devices SET description = ? WHERE id IN (?)", string(body),
		legacyDeviceScope(database, user).Select("d.id").Where("d.id = ?", id)).Error
	legacyPublicResult(c, err, "legacy-device-description")
}

type legacyLocationPoint struct {
	Lat    *float64 `json:"lat"`
	Lon    *float64 `json:"lon"`
	TS     *int64   `json:"ts" gorm:"column:ts"`
	Source *string  `json:"source"`
}

func LegacyDeviceLocation(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	device, err := legacyDeviceByNumber(database, user, c.Param("deviceNumber"))
	if err != nil {
		legacyPublicResult(c, err, "legacy-device-location")
		return
	}
	var latest legacyLocationPoint
	err = database.Table("plugin_devicelocation_latest").Where("deviceid = ? AND customerid = ?", device.ID, user.CustomerID).
		Limit(1).Find(&latest).Error
	if err != nil {
		legacyPublicResult(c, err, "legacy-device-location")
		return
	}
	history := make([]legacyLocationPoint, 0)
	err = database.Table("plugin_devicelocation_history").Where("deviceid = ? AND customerid = ?", device.ID, user.CustomerID).
		Order("ts DESC, id DESC").Limit(100).Find(&history).Error
	if err != nil {
		legacyPublicResult(c, err, "legacy-device-location")
		return
	}
	legacyPublicData(c, struct {
		legacyLocationPoint
		DeviceNumber string                `json:"deviceNumber"`
		History      []legacyLocationPoint `json:"history"`
	}{latest, device.Number, history})
}

type legacyInventoryApp struct {
	Pkg     *string `json:"pkg"`
	Name    *string `json:"name"`
	Version *string `json:"version"`
	System  *bool   `json:"system"`
}

func LegacyDeviceInventory(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	device, err := legacyDeviceByNumber(database, user, c.Param("deviceNumber"))
	if err != nil {
		legacyPublicResult(c, err, "legacy-device-inventory")
		return
	}
	var record struct {
		LastUpdate *int64 `gorm:"column:lastupdate"`
		Apps       []byte
	}
	err = database.Table("plugin_deviceinventory").Select("lastupdate, apps").
		Where("deviceid = ? AND customerid = ?", device.ID, user.CustomerID).Limit(1).Find(&record).Error
	if err != nil {
		legacyPublicResult(c, err, "legacy-device-inventory")
		return
	}
	var apps []legacyInventoryApp
	if json.Unmarshal(record.Apps, &apps) != nil || apps == nil {
		apps = []legacyInventoryApp{}
	}
	legacyPublicData(c, gin.H{"deviceNumber": device.Number, "lastUpdate": record.LastUpdate, "applications": apps})
}

func LegacyUploadDeviceInventory(hashSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		var input struct {
			DeviceID     string
			Hash         string
			Applications []legacyInventoryApp
		}
		if !decodeLegacyJSON(c, &input) {
			return
		}
		number := strings.TrimSuffix(strings.TrimPrefix(input.DeviceID, "\""), "\"")
		hash := strings.TrimSuffix(strings.TrimPrefix(input.Hash, "\""), "\"")
		if number == "" {
			androidSyncResponse(c, "deviceId is required")
			return
		}
		if hash == "" {
			androidSyncResponse(c, "hash is required")
			return
		}
		// Existing Android launchers sign inventory with MD5(deviceId + secret).
		sum := md5.Sum([]byte(number + hashSecret))
		if hashSecret == "" || subtle.ConstantTimeCompare([]byte(strings.ToLower(hash)), []byte(hex.EncodeToString(sum[:]))) != 1 {
			androidSyncResponse(c, "Invalid hash")
			return
		}
		database := legacyRequestDB(c)
		if database == nil {
			legacyPublicResult(c, errLegacyDatabaseUnavailable, "legacy-inventory-upload")
			return
		}
		if input.Applications == nil {
			input.Applications = []legacyInventoryApp{}
		}
		apps, err := json.Marshal(input.Applications)
		if err != nil {
			legacyPublicResult(c, err, "legacy-inventory-upload")
			return
		}
		err = database.Transaction(func(tx *gorm.DB) error {
			device, _, err := findAndroidSyncDeviceByNumber(tx, &number)
			if err != nil {
				return err
			}
			if device.ID == 0 {
				return gorm.ErrRecordNotFound
			}
			if err := requireAndroidPlugin(tx, device.CustomerID, "deviceinventory"); err != nil {
				return err
			}
			return tx.Exec(`INSERT INTO plugin_deviceinventory (customerid, deviceid, lastupdate, apps)
				VALUES (?, ?, ?, ?::jsonb) ON CONFLICT (deviceid) DO UPDATE
				SET lastupdate = excluded.lastupdate, apps = excluded.apps
				WHERE plugin_deviceinventory.customerid = excluded.customerid`,
				device.CustomerID, device.ID, time.Now().UnixMilli(), string(apps)).Error
		})
		legacyPublicResult(c, err, "legacy-inventory-upload")
	}
}
