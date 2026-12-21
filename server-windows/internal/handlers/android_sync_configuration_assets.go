package handlers

import (
	"fmt"
	"net/url"
	"strings"

	"gorm.io/gorm"
)

type androidConfigurationApp struct {
	ID              int     `json:"id"`
	Name            *string `json:"name,omitempty"`
	Package         *string `gorm:"column:pkg" json:"pkg,omitempty"`
	Version         *string `json:"version,omitempty"`
	Code            int     `json:"code,omitempty"`
	URL             *string `json:"url,omitempty"`
	ShowIcon        bool    `gorm:"column:showicon" json:"showIcon,omitempty"`
	UseKiosk        bool    `gorm:"column:usekiosk" json:"useKiosk,omitempty"`
	Remove          bool    `json:"remove,omitempty"`
	System          bool    `json:"system,omitempty"`
	RunAfterInstall bool    `gorm:"column:runafterinstall" json:"runAfterInstall,omitempty"`
	RunAtBoot       bool    `gorm:"column:runatboot" json:"runAtBoot,omitempty"`
	SkipVersion     bool    `gorm:"column:skipversion" json:"skipVersion,omitempty"`
	IconText        string  `gorm:"column:icontext" json:"iconText,omitempty"`
	Icon            *string `json:"icon,omitempty"`
	Type            *string `json:"type,omitempty"`
	ScreenOrder     *int    `gorm:"column:screenorder" json:"screenOrder,omitempty"`
	KeyCode         *int    `gorm:"column:keycode" json:"keyCode,omitempty"`
	Bottom          bool    `json:"bottom,omitempty"`
	LongTap         bool    `gorm:"column:longtap" json:"longTap,omitempty"`
	Intent          *string `json:"intent,omitempty"`
}

func loadAndroidConfigurationApps(tx *gorm.DB, device androidConfigurationDevice, arch, baseURL, filesDir string) ([]androidConfigurationApp, error) {
	var apps = make([]androidConfigurationApp, 0)
	err := tx.Raw(`
		SELECT a.id, a.name, a.pkg, v.version, v.versioncode AS code,
			CASE WHEN v.split AND @arch = 'arm64' THEN v.urlarm64
				 WHEN v.split AND @arch = 'armeabi' THEN v.urlarmeabi ELSE v.url END AS url,
			COALESCE(ca.showicon, a.showicon) AS showicon, ca.remove, a.usekiosk, a.system,
			a.runafterinstall, a.runatboot, cap.skipversioncheck AS skipversion,
			a.icontext, f.filepath AS icon, a.type, ca.screenorder, ca.keycode, ca.bottom, ca.longtap, a.intent
		FROM configurationapplications ca
		JOIN applicationversions v ON v.id = ca.applicationversionid
		JOIN applications a ON a.id = v.applicationid
		JOIN applicationversions latest ON latest.id = a.latestversion AND latest.applicationid = a.id
		JOIN customers owner ON owner.id = a.customerid
		LEFT JOIN configurationapplicationparameters cap ON cap.applicationid = a.id AND cap.configurationid = ca.configurationid
		LEFT JOIN icons i ON i.id = a.iconid
		LEFT JOIN uploadedfiles f ON f.id = i.fileid
		WHERE ca.configurationid = @config AND (a.customerid = @customer OR owner.master AND NOT EXISTS (
			SELECT 1 FROM applications local
			JOIN applicationversions lv ON lv.applicationid = local.id
			WHERE local.customerid = @customer AND local.pkg = a.pkg AND lv.version = v.version
		))`, map[string]any{"arch": arch, "config": device.ConfigurationID, "customer": device.CustomerID}).Scan(&apps).Error
	if err != nil {
		return nil, err
	}
	for i := range apps {
		if icon := apps[i].Icon; icon != nil && !androidConfigurationBlank(*icon) {
			fullURL := androidConfigurationFileURL(baseURL, androidJavaURLEncode(filesDir), androidJavaURLEncode(*icon))
			apps[i].Icon = &fullURL
		}
	}
	return apps, nil
}

type androidConfigurationAppSetting struct {
	PackageID  string `gorm:"column:pkg" json:"packageId"`
	Name       string `json:"name"`
	Type       int    `gorm:"-" json:"type"`
	Value      string `json:"value"`
	ReadOnly   bool   `gorm:"column:readonly" json:"readonly,omitempty"`
	LastUpdate int64  `gorm:"column:lastupdate" json:"lastUpdate"`
	Variable   bool   `json:"variable,omitempty"`
}

func loadAndroidConfigurationAppSettings(tx *gorm.DB, device androidConfigurationDevice) ([]androidConfigurationAppSetting, error) {
	var rows []struct {
		Setting       androidConfigurationAppSetting `gorm:"embedded"`
		ApplicationID int                            `gorm:"column:applicationid"`
		StoredType    string                         `gorm:"column:type"`
		DeviceSetting bool                           `gorm:"column:devicesetting"`
	}
	err := tx.Raw(`
		SELECT s.applicationid, a.pkg, s.name, s.type, s.value, s.readonly, s.lastupdate, s.variable, s.devicesetting
		FROM (
			SELECT applicationid, name, type, value, readonly, lastupdate, variable, FALSE AS devicesetting
			FROM configurationapplicationsettings WHERE extrefid = ?
			UNION ALL
			SELECT applicationid, name, type, value, readonly, lastupdate, variable, TRUE AS devicesetting
			FROM deviceapplicationsettings WHERE extrefid = ?
		) s JOIN applications a ON a.id = s.applicationid WHERE s.value IS NOT NULL
		ORDER BY s.devicesetting`, device.ConfigurationID, device.ID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	type settingKey struct {
		ApplicationID int
		Name          string
	}
	overrides := make(map[settingKey]bool)
	for _, row := range rows {
		if row.DeviceSetting && !androidConfigurationBlank(row.Setting.Value) {
			key := settingKey{row.ApplicationID, row.Setting.Name}
			if overrides[key] {
				return nil, fmt.Errorf("duplicate Android application setting for device %d", device.ID)
			}
			overrides[key] = true
		}
	}
	settings := make([]androidConfigurationAppSetting, 0, len(rows))
	for _, row := range rows {
		setting := row.Setting
		if androidConfigurationBlank(setting.Value) || (!row.DeviceSetting && overrides[settingKey{row.ApplicationID, setting.Name}]) {
			continue
		}
		switch row.StoredType {
		case "STRING":
			setting.Type = 1
		case "INTEGER":
			setting.Type = 2
		case "BOOLEAN":
			setting.Type = 3
		default:
			return nil, fmt.Errorf("unsupported Android application setting type for device %d", device.ID)
		}
		setting.Value = substituteAndroidConfigurationVariables(setting.Value, device)
		settings = append(settings, setting)
	}
	return settings, nil
}

func substituteAndroidConfigurationVariables(value string, device androidConfigurationDevice) string {
	for _, token := range []struct {
		Name  string
		Value *string
	}{
		{"%NUMBER%", &device.Number}, {"%IMEI%", device.IMEI}, {"%PHONE%", device.Phone},
		{"%DESCRIPTION%", device.Description}, {"%CUSTOM1%", device.Custom1}, {"%CUSTOM2%", device.Custom2}, {"%CUSTOM3%", device.Custom3},
	} {
		replacement := ""
		if token.Value != nil {
			replacement = *token.Value
		}
		value = strings.ReplaceAll(value, token.Name, replacement)
	}
	return value
}

type androidConfigurationFile struct {
	Path       *string `json:"path"`
	URL        *string `gorm:"-" json:"url,omitempty"`
	Remove     bool    `json:"remove,omitempty"`
	LastUpdate *int64  `gorm:"column:lastupdate" json:"lastUpdate,omitempty"`
	VarContent bool    `gorm:"column:varcontent" json:"varContent,omitempty"`
}

func loadAndroidConfigurationFiles(tx *gorm.DB, configID int, baseURL, filesDir string) ([]androidConfigurationFile, error) {
	var rows []struct {
		File        androidConfigurationFile `gorm:"embedded"`
		ExternalURL *string                  `gorm:"column:externalurl"`
		FilePath    *string                  `gorm:"column:filepath"`
	}
	err := tx.Raw(`SELECT COALESCE(cf.devicepath, f.devicepath) AS path, cf.remove,
		f.uploadtime AS lastupdate, f.replacevariables AS varcontent,
		CASE WHEN f.external THEN f.externalurl END AS externalurl,
		CASE WHEN NOT f.external THEN f.filepath END AS filepath
		FROM configurationfiles cf LEFT JOIN uploadedfiles f ON f.id = cf.fileid
		WHERE cf.configurationid = ? ORDER BY cf.id`, configID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	files := make([]androidConfigurationFile, 0, len(rows))
	for _, row := range rows {
		file := row.File
		file.URL = row.ExternalURL
		if file.URL == nil && row.FilePath != nil {
			fullURL := androidConfigurationFileURL(baseURL, filesDir, *row.FilePath)
			file.URL = &fullURL
		}
		if file.Path != nil && (file.URL != nil || file.Remove) {
			files = append(files, file)
		}
	}
	return files, nil
}

func androidConfigurationFileURL(baseURL, filesDir, path string) string {
	if filesDir == "" {
		return baseURL + "/files/" + path
	}
	return baseURL + "/files/" + filesDir + "/" + path
}

func androidAPKFileURL(baseURL, filesDir, name string) string {
	filePath := androidConfigurationFileURL("", filesDir, name)
	escaped := (&url.URL{Path: filePath}).EscapedPath()
	// The legacy download route treats a literal plus as a space.
	return baseURL + strings.ReplaceAll(escaped, "+", "%2B")
}

func androidJavaURLEncode(value string) string {
	return strings.NewReplacer("%2A", "*", "~", "%7E").Replace(url.QueryEscape(value))
}

func androidConfigurationBlank(value string) bool {
	return strings.TrimFunc(value, func(char rune) bool { return char <= ' ' }) == ""
}
