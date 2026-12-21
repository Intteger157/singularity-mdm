package handlers

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func AndroidLegacyDeviceInfoSettings(c *gin.Context) {
	database, device, err := androidPluginDevice(c, "deviceinfo")
	if err != nil {
		legacyPublicResult(c, err, "android-device-info-settings")
		return
	}
	settings := struct {
		IntervalMins int  `json:"intervalMins" gorm:"column:intervalmins"`
		SendData     bool `json:"sendData" gorm:"column:senddata"`
	}{IntervalMins: 15}
	if err := database.Table("plugin_deviceinfo_settings").Select("intervalmins, senddata").
		Where("customerid = ?", device.CustomerID).Take(&settings).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		legacyPublicResult(c, err, "android-device-info-settings")
		return
	}
	legacyPublicData(c, settings)
}

type androidDetailedInfo struct {
	Timestamp int64                  `json:"ts"`
	Device    *androidDetailedDevice `json:"device"`
	WiFi      *androidDetailedWiFi   `json:"wifi"`
	GPS       *androidDetailedGPS    `json:"gps"`
	Mobile    *androidDetailedMobile `json:"mobile"`
	Mobile2   *androidDetailedMobile `json:"mobile2"`
}

type androidDetailedDevice struct {
	BatteryLevel    *int
	BatteryCharging *string
	IP              *string
	Keyguard        *bool
	RingVolume      *int
	WiFi            *bool
	MobileData      *bool
	GPS             *bool
	Bluetooth       *bool
	USBStorage      *bool
	MemoryTotal     *int
	MemoryAvailable *int
}

type androidDetailedWiFi struct {
	RSSI     *int
	SSID     *string
	Security *string
	State    *string
	IP       *string
	TX       *int64
	RX       *int64
}

type androidDetailedGPS struct {
	State  *string
	Lat    *float64
	Lon    *float64
	Alt    *float64
	Speed  *float64
	Course *float64
}

type androidDetailedMobile struct {
	RSSI     *int
	Carrier  *string
	Data     *bool
	IP       *string
	State    *string
	SIMState *string
	TX       *int64
	RX       *int64
}

func AndroidLegacyUploadDeviceInfo(c *gin.Context) {
	var records []*androidDetailedInfo
	if err := json.NewDecoder(c.Request.Body).Decode(&records); err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	database, device, err := androidPluginDevice(c, "deviceinfo")
	if err == nil {
		err = database.Transaction(func(tx *gorm.DB) error {
			return storeAndroidDeviceInfo(tx, device, records)
		})
	}
	legacyPublicResult(c, err, "android-device-info")
}

func storeAndroidDeviceInfo(tx *gorm.DB, device androidSyncDevice, records []*androidDetailedInfo) error {
	if records == nil {
		return errors.New("missing device info list")
	}
	for _, record := range records {
		if record == nil {
			return errors.New("missing device info record")
		}
		var id int
		if err := tx.Raw(`INSERT INTO plugin_deviceinfo_deviceparams (deviceid, customerid, ts)
			VALUES (?, ?, ?) RETURNING id`, device.ID, device.CustomerID, record.Timestamp).Scan(&id).Error; err != nil {
			return err
		}
		if err := storeAndroidDeviceInfoGroups(tx, id, record); err != nil {
			return err
		}
	}
	for _, record := range records {
		if gps := record.GPS; gps != nil && gps.Lat != nil && gps.Lon != nil {
			location := &androidSyncLocation{Lat: gps.Lat, Lon: gps.Lon}
			if err := tx.Transaction(func(savepoint *gorm.DB) error {
				return saveAndroidLocation(savepoint, device, location, record.Timestamp, "deviceinfo")
			}); err != nil {
				// Location collection is an optional listener in Java.
				log.Printf("[android-device-info] location update failed (%T)", err)
			}
		}
	}
	return nil
}

func storeAndroidDeviceInfoGroups(tx *gorm.DB, id int, record *androidDetailedInfo) error {
	if d := record.Device; d != nil {
		if err := tx.Exec(`INSERT INTO plugin_deviceinfo_deviceparams_device
			(recordid, batterylevel, batterycharging, ip, keyguard, ringvolume, wifi, mobiledata,
			 gps, bluetooth, usbstorage, memorytotal, memoryavailable) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, d.BatteryLevel, d.BatteryCharging, d.IP, d.Keyguard, d.RingVolume, d.WiFi, d.MobileData,
			d.GPS, d.Bluetooth, d.USBStorage, d.MemoryTotal, d.MemoryAvailable).Error; err != nil {
			return err
		}
	}
	if w := record.WiFi; w != nil {
		if err := tx.Exec(`INSERT INTO plugin_deviceinfo_deviceparams_wifi
			(recordid, rssi, ssid, security, state, ip, tx, rx) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			id, w.RSSI, w.SSID, w.Security, w.State, w.IP, w.TX, w.RX).Error; err != nil {
			return err
		}
	}
	if g := record.GPS; g != nil {
		if err := tx.Exec(`INSERT INTO plugin_deviceinfo_deviceparams_gps
			(recordid, state, lat, lon, alt, speed, course) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			id, g.State, g.Lat, g.Lon, g.Alt, g.Speed, g.Course).Error; err != nil {
			return err
		}
	}
	for _, slot := range []struct {
		data  *androidDetailedMobile
		table string
	}{{record.Mobile, "plugin_deviceinfo_deviceparams_mobile"}, {record.Mobile2, "plugin_deviceinfo_deviceparams_mobile2"}} {
		if m := slot.data; m != nil {
			if err := tx.Exec("INSERT INTO "+slot.table+`
				(recordid, rssi, carrier, data, ip, state, simstate, tx, rx) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				id, m.RSSI, m.Carrier, m.Data, m.IP, m.State, m.SIMState, m.TX, m.RX).Error; err != nil {
				return err
			}
		}
	}
	return nil
}
