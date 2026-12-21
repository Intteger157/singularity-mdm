package handlers

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

type androidConfigurationDesign struct {
	BackgroundColor    *string `gorm:"column:backgroundcolor" json:"backgroundColor"`
	TextColor          *string `gorm:"column:textcolor" json:"textColor"`
	BackgroundImageURL *string `gorm:"column:backgroundimageurl" json:"backgroundImageUrl"`
	IconSize           *string `gorm:"column:iconsize" json:"iconSize"`
	Title              *string `gorm:"-" json:"title"`
}

// Policy fields share their types with the legacy configurations table. The nullable
// booleans distinguish an explicit false from a setting omitted by the server.
type androidConfigurationPolicy struct {
	GPS                 *bool   `gorm:"column:gps" json:"gps,omitempty"`
	Bluetooth           *bool   `json:"bluetooth,omitempty"`
	WiFi                *bool   `gorm:"column:wifi" json:"wifi,omitempty"`
	MobileData          *bool   `gorm:"column:mobiledata" json:"mobileData,omitempty"`
	USBStorage          *bool   `gorm:"column:usbstorage" json:"usbStorage,omitempty"`
	LockStatusBar       bool    `gorm:"column:blockstatusbar" json:"lockStatusBar"`
	SystemUpdateType    int     `gorm:"column:systemupdatetype" json:"systemUpdateType"`
	SystemUpdateFrom    *string `gorm:"column:systemupdatefrom" json:"systemUpdateFrom,omitempty"`
	SystemUpdateTo      *string `gorm:"column:systemupdateto" json:"systemUpdateTo,omitempty"`
	RequestUpdates      *string `gorm:"column:requestupdates" json:"requestUpdates"`
	DisableLocation     *bool   `gorm:"column:disablelocation" json:"disableLocation"`
	AppPermissions      *string `gorm:"column:apppermissions" json:"appPermissions"`
	PushOptions         *string `gorm:"column:pushoptions" json:"pushOptions"`
	KeepaliveTime       *int    `gorm:"column:keepalivetime" json:"keepaliveTime"`
	AutoBrightness      *bool   `gorm:"column:autobrightness" json:"autoBrightness,omitempty"`
	Brightness          *int    `json:"brightness,omitempty"`
	ManageTimeout       *bool   `gorm:"column:managetimeout" json:"manageTimeout,omitempty"`
	Timeout             *int    `json:"timeout,omitempty"`
	LockVolume          *bool   `gorm:"column:lockvolume" json:"lockVolume,omitempty"`
	ManageVolume        *bool   `gorm:"column:managevolume" json:"manageVolume,omitempty"`
	Volume              *int    `json:"volume,omitempty"`
	ScheduleAppUpdate   *bool   `gorm:"column:scheduleappupdate" json:"scheduleAppUpdate,omitempty"`
	AppUpdateFrom       *string `gorm:"column:appupdatefrom" json:"appUpdateFrom,omitempty"`
	AppUpdateTo         *string `gorm:"column:appupdateto" json:"appUpdateTo,omitempty"`
	DownloadUpdates     *string `gorm:"column:downloadupdates" json:"downloadUpdates,omitempty"`
	PasswordMode        *string `gorm:"column:passwordmode" json:"passwordMode"`
	Orientation         *int    `json:"orientation"`
	DisplayStatus       *bool   `gorm:"column:displaystatus" json:"displayStatus"`
	RunDefaultLauncher  *bool   `gorm:"column:rundefaultlauncher" json:"runDefaultLauncher"`
	DisableScreenshots  *bool   `gorm:"column:disablescreenshots" json:"disableScreenshots"`
	AutostartForeground *bool   `gorm:"column:autostartforeground" json:"autostartForeground"`
	TimeZone            *string `gorm:"column:timezone" json:"timeZone"`
	AllowedClasses      *string `gorm:"column:allowedclasses" json:"allowedClasses"`
	NewServerURL        *string `gorm:"column:newserverurl" json:"newServerUrl"`
	LockSafeSettings    *bool   `gorm:"column:locksafesettings" json:"lockSafeSettings"`
	Permissive          *bool   `json:"permissive"`
	KioskExit           *bool   `gorm:"column:kioskexit" json:"kioskExit"`
	ShowWiFi            *bool   `gorm:"column:showwifi" json:"showWifi"`
	KioskMode           bool    `gorm:"column:kioskmode" json:"kioskMode"`
	KioskHome           *bool   `gorm:"column:kioskhome" json:"kioskHome,omitempty"`
	KioskRecents        *bool   `gorm:"column:kioskrecents" json:"kioskRecents,omitempty"`
	KioskNotifications  *bool   `gorm:"column:kiosknotifications" json:"kioskNotifications,omitempty"`
	KioskSystemInfo     *bool   `gorm:"column:kiosksysteminfo" json:"kioskSystemInfo,omitempty"`
	KioskKeyguard       *bool   `gorm:"column:kioskkeyguard" json:"kioskKeyguard,omitempty"`
	KioskLockButtons    *bool   `gorm:"column:kiosklockbuttons" json:"kioskLockButtons,omitempty"`
	KioskScreenOn       *bool   `gorm:"column:kioskscreenon" json:"kioskScreenOn,omitempty"`
	Restrictions        *string `json:"restrictions,omitempty"`
}

type androidConfigurationRow struct {
	Design                   androidConfigurationDesign `gorm:"embedded"`
	Policy                   androidConfigurationPolicy `gorm:"embedded"`
	Password                 *string
	UseDefaultDesignSettings bool    `gorm:"column:usedefaultdesignsettings"`
	DesktopHeader            *string `gorm:"column:desktopheader"`
	DesktopHeaderTemplate    *string `gorm:"column:desktopheadertemplate"`
	ContentAppID             *int    `gorm:"column:contentappid"`
}

type androidConfigurationSettings struct {
	Design                androidConfigurationDesign `gorm:"embedded"`
	DesktopHeader         *string                    `gorm:"column:desktopheader"`
	DesktopHeaderTemplate *string                    `gorm:"column:desktopheadertemplate"`
	CustomSend1           bool                       `gorm:"column:customsend1"`
	CustomSend2           bool                       `gorm:"column:customsend2"`
	CustomSend3           bool                       `gorm:"column:customsend3"`
	SendDescription       bool                       `gorm:"column:senddescription"`
}

type androidConfigurationData struct {
	androidConfigurationDesign
	androidConfigurationPolicy
	Password            string                           `json:"password"`
	IMEI                *string                          `json:"imei"`
	Phone               *string                          `json:"phone"`
	MainApp             *string                          `json:"mainApp,omitempty"`
	NewNumber           *string                          `json:"newNumber,omitempty"`
	Custom1             *string                          `json:"custom1,omitempty"`
	Custom2             *string                          `json:"custom2,omitempty"`
	Custom3             *string                          `json:"custom3,omitempty"`
	Description         *string                          `json:"description,omitempty"`
	AppName             string                           `json:"appName,omitempty"`
	Vendor              string                           `json:"vendor,omitempty"`
	Applications        []androidConfigurationApp        `json:"applications"`
	ApplicationSettings []androidConfigurationAppSetting `json:"applicationSettings"`
	Files               []androidConfigurationFile       `json:"files"`
	androidConfigurationPluginFields
}

func buildAndroidConfiguration(tx *gorm.DB, device androidConfigurationDevice, newNumber *string, arch string, options AndroidConfigurationOptions) (androidConfigurationData, error) {
	var data androidConfigurationData
	var config androidConfigurationRow
	if err := tx.Table("configurations").Where("id = ?", device.ConfigurationID).Take(&config).Error; err != nil {
		return data, err
	}
	var customer struct {
		FilesDir string `gorm:"column:filesdir"`
	}
	if err := tx.Table("customers").Select("filesdir").Where("id = ?", device.CustomerID).Take(&customer).Error; err != nil {
		return data, err
	}
	var settings androidConfigurationSettings
	foundSettings := tx.Table("settings").Where("customerid = ?", device.CustomerID).Limit(1).Find(&settings)
	if foundSettings.Error != nil {
		return data, foundSettings.Error
	}
	if config.Password == nil {
		return data, fmt.Errorf("missing Android configuration password for configuration %d", device.ConfigurationID)
	}
	digest := md5.Sum([]byte(*config.Password))
	data.Password = strings.ToUpper(hex.EncodeToString(digest[:]))
	data.IMEI, data.Phone, data.NewNumber = device.IMEI, device.Phone, newNumber
	data.AppName, data.Vendor = options.AppName, options.Vendor
	data.androidConfigurationPolicy = config.Policy
	data.androidConfigurationPolicy.prepareForLauncher()
	if config.UseDefaultDesignSettings {
		if foundSettings.RowsAffected != 0 {
			data.androidConfigurationDesign = settings.Design
			data.androidConfigurationDesign.prepareForLauncher(settings.DesktopHeader, settings.DesktopHeaderTemplate)
		}
	} else {
		data.androidConfigurationDesign = config.Design
		data.androidConfigurationDesign.prepareForLauncher(config.DesktopHeader, config.DesktopHeaderTemplate)
	}
	if settings.CustomSend1 {
		data.Custom1 = device.Custom1
	}
	if settings.CustomSend2 {
		data.Custom2 = device.Custom2
	}
	if settings.CustomSend3 {
		data.Custom3 = device.Custom3
	}
	if settings.SendDescription {
		data.Description = device.Description
	}
	if data.KioskMode && config.ContentAppID != nil {
		var application struct {
			Package *string `gorm:"column:pkg"`
		}
		if err := tx.Raw(`SELECT a.pkg FROM applications a JOIN applicationversions v ON v.applicationid = a.id
			WHERE v.id = ?`, *config.ContentAppID).Scan(&application).Error; err != nil {
			return data, err
		}
		data.MainApp = application.Package
	}
	var err error
	data.Applications, err = loadAndroidConfigurationApps(tx, device, arch, options.BaseURL, customer.FilesDir)
	if err != nil {
		return data, err
	}
	data.ApplicationSettings, err = loadAndroidConfigurationAppSettings(tx, device)
	if err != nil {
		return data, err
	}
	data.Files, err = loadAndroidConfigurationFiles(tx, device.ConfigurationID, options.BaseURL, customer.FilesDir)
	if err != nil {
		return data, err
	}
	err = loadAndroidConfigurationPlugins(tx, device, &data.androidConfigurationPluginFields)
	return data, err
}

var (
	androidIconSizes       = map[string]string{"SMALL": "100", "MEDIUM": "120", "LARGE": "140"}
	androidDesktopHeaders  = map[string]string{"NO_HEADER": "none", "DEVICE_ID": "deviceId", "DESCRIPTION": "description", "CUSTOM1": "custom1", "CUSTOM2": "custom2", "CUSTOM3": "custom3"}
	androidLocationModes   = map[string]string{"GPS": "gps", "WIFI": "network"}
	androidPermissionModes = map[string]string{"ASKLOCATION": "asklocation", "DENYLOCATION": "denylocation", "ASKALL": "askall"}
	androidDownloadModes   = map[string]string{"LIMITED": "limited", "WIFI": "wifi"}
)

func androidTransmittedEnum(mapping map[string]string, stored *string) *string {
	if stored != nil {
		if result, ok := mapping[*stored]; ok {
			return &result
		}
	}
	return nil
}

func (design *androidConfigurationDesign) prepareForLauncher(header, template *string) {
	if design.IconSize == nil {
		defaultSize := "SMALL"
		design.IconSize = &defaultSize
	}
	design.IconSize = androidTransmittedEnum(androidIconSizes, design.IconSize)
	if header == nil {
		defaultHeader := "NO_HEADER"
		header = &defaultHeader
	}
	design.Title = androidTransmittedEnum(androidDesktopHeaders, header)
	if *header == "TEMPLATE" {
		design.Title = template
	}
}

func (policy *androidConfigurationPolicy) prepareForLauncher() {
	policy.RequestUpdates = androidTransmittedEnum(androidLocationModes, policy.RequestUpdates)
	policy.AppPermissions = androidTransmittedEnum(androidPermissionModes, policy.AppPermissions)
	policy.DownloadUpdates = androidTransmittedEnum(androidDownloadModes, policy.DownloadUpdates)
	if policy.AutoBrightness == nil || *policy.AutoBrightness {
		policy.Brightness = nil
	}
	policy.ManageTimeout = androidTrueOnly(policy.ManageTimeout)
	if policy.ManageTimeout == nil {
		policy.Timeout = nil
	}
	policy.ManageVolume = androidTrueOnly(policy.ManageVolume)
	if policy.ManageVolume == nil {
		policy.Volume = nil
	}
	if policy.SystemUpdateType != 2 {
		policy.SystemUpdateFrom, policy.SystemUpdateTo = nil, nil
	}
	policy.ScheduleAppUpdate = androidTrueOnly(policy.ScheduleAppUpdate)
	if policy.ScheduleAppUpdate == nil {
		policy.AppUpdateFrom, policy.AppUpdateTo = nil, nil
	}
	policy.DisplayStatus = androidTrueOnly(policy.DisplayStatus)
	policy.KioskHome = androidTrueOnly(policy.KioskHome)
	policy.KioskRecents = androidTrueOnly(policy.KioskRecents)
	policy.KioskNotifications = androidTrueOnly(policy.KioskNotifications)
	policy.KioskSystemInfo = androidTrueOnly(policy.KioskSystemInfo)
	policy.KioskKeyguard = androidTrueOnly(policy.KioskKeyguard)
	policy.KioskLockButtons = androidTrueOnly(policy.KioskLockButtons)
	policy.KioskScreenOn = androidTrueOnly(policy.KioskScreenOn)
}

func androidTrueOnly(value *bool) *bool {
	if value != nil && *value {
		return value
	}
	return nil
}
