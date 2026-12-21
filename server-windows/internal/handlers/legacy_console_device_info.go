package handlers

import (
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type legacyDynamicDeviceInfo struct {
	LatestUpdateTime         *int64   `json:"latestUpdateTime" gorm:"column:latestupdatetime"`
	LatestUpdateInterval     *int64   `json:"latestUpdateInterval" gorm:"column:latestupdateinterval"`
	LatestUpdateIntervalType *string  `json:"latestUpdateIntervalType" gorm:"column:latestupdateintervaltype"`
	DeviceBatteryLevel       *int     `json:"deviceBatteryLevel" gorm:"column:devicebatterylevel"`
	DeviceBatteryCharging    *string  `json:"deviceBatteryCharging" gorm:"column:devicebatterycharging"`
	DeviceIPAddress          *string  `json:"deviceIpAddress" gorm:"column:deviceipaddress"`
	DeviceKeyguard           *bool    `json:"deviceKeyguard" gorm:"column:devicekeyguard"`
	DeviceRingVolume         *int     `json:"deviceRingVolume" gorm:"column:deviceringvolume"`
	DeviceWifiEnabled        *bool    `json:"deviceWifiEnabled" gorm:"column:devicewifienabled"`
	DeviceMobileDataEnabled  *bool    `json:"deviceMobileDataEnabled" gorm:"column:devicemobiledataenabled"`
	DeviceGpsEnabled         *bool    `json:"deviceGpsEnabled" gorm:"column:devicegpsenabled"`
	DeviceBluetoothEnabled   *bool    `json:"deviceBluetoothEnabled" gorm:"column:devicebluetoothenabled"`
	DeviceUsbEnabled         *bool    `json:"deviceUsbEnabled" gorm:"column:deviceusbenabled"`
	DeviceMemoryTotal        *int     `json:"deviceMemoryTotal" gorm:"column:devicememorytotal"`
	DeviceMemoryAvailable    *int     `json:"deviceMemoryAvailable" gorm:"column:devicememoryavailable"`
	WifiRssi                 *int     `json:"wifiRssi" gorm:"column:wifirssi"`
	WifiSsid                 *string  `json:"wifiSsid" gorm:"column:wifissid"`
	WifiSecurity             *string  `json:"wifiSecurity" gorm:"column:wifisecurity"`
	WifiState                *string  `json:"wifiState" gorm:"column:wifistate"`
	WifiIPAddress            *string  `json:"wifiIpAddress" gorm:"column:wifiipaddress"`
	WifiTx                   *int64   `json:"wifiTx" gorm:"column:wifitx"`
	WifiRx                   *int64   `json:"wifiRx" gorm:"column:wifirx"`
	GpsState                 *string  `json:"gpsState" gorm:"column:gpsstate"`
	GpsLat                   *float64 `json:"gpsLat" gorm:"column:gpslat"`
	GpsLon                   *float64 `json:"gpsLon" gorm:"column:gpslon"`
	GpsAlt                   *float64 `json:"gpsAlt" gorm:"column:gpsalt"`
	GpsSpeed                 *float64 `json:"gpsSpeed" gorm:"column:gpsspeed"`
	GpsCourse                *float64 `json:"gpsCourse" gorm:"column:gpscourse"`
	Mobile1Rssi              *int     `json:"mobile1Rssi" gorm:"column:mobile1rssi"`
	Mobile1Carrier           *string  `json:"mobile1Carrier" gorm:"column:mobile1carrier"`
	Mobile1DataEnabled       *bool    `json:"mobile1DataEnabled" gorm:"column:mobile1dataenabled"`
	Mobile1IpAddress         *string  `json:"mobile1IpAddress" gorm:"column:mobile1ipaddress"`
	Mobile1State             *string  `json:"mobile1State" gorm:"column:mobile1state"`
	Mobile1SimState          *string  `json:"mobile1SimState" gorm:"column:mobile1simstate"`
	Mobile1Tx                *int64   `json:"mobile1Tx" gorm:"column:mobile1tx"`
	Mobile1Rx                *int64   `json:"mobile1Rx" gorm:"column:mobile1rx"`
	Mobile2Rssi              *int     `json:"mobile2Rssi" gorm:"column:mobile2rssi"`
	Mobile2Carrier           *string  `json:"mobile2Carrier" gorm:"column:mobile2carrier"`
	Mobile2DataEnabled       *bool    `json:"mobile2DataEnabled" gorm:"column:mobile2dataenabled"`
	Mobile2IpAddress         *string  `json:"mobile2IpAddress" gorm:"column:mobile2ipaddress"`
	Mobile2State             *string  `json:"mobile2State" gorm:"column:mobile2state"`
	Mobile2SimState          *string  `json:"mobile2SimState" gorm:"column:mobile2simstate"`
	Mobile2Tx                *int64   `json:"mobile2Tx" gorm:"column:mobile2tx"`
	Mobile2Rx                *int64   `json:"mobile2Rx" gorm:"column:mobile2rx"`
}

const legacyDeviceInfoColumns = `
	p.ts AS latestupdatetime,
	main.batterylevel AS devicebatterylevel,
	main.batterycharging AS devicebatterycharging,
	main.ip AS deviceipaddress,
	main.keyguard AS devicekeyguard,
	main.ringvolume AS deviceringvolume,
	main.wifi AS devicewifienabled,
	main.mobiledata AS devicemobiledataenabled,
	main.gps AS devicegpsenabled,
	main.bluetooth AS devicebluetoothenabled,
	main.usbstorage AS deviceusbenabled,
	main.memorytotal AS devicememorytotal,
	main.memoryavailable AS devicememoryavailable,
	wifi.rssi AS wifirssi,
	wifi.ssid AS wifissid,
	wifi.security AS wifisecurity,
	wifi.state AS wifistate,
	wifi.ip AS wifiipaddress,
	wifi.tx AS wifitx,
	wifi.rx AS wifirx,
	gps.state AS gpsstate,
	gps.lat AS gpslat,
	gps.lon AS gpslon,
	gps.alt AS gpsalt,
	gps.speed AS gpsspeed,
	gps.course AS gpscourse,
	mobile.rssi AS mobile1rssi,
	mobile.carrier AS mobile1carrier,
	mobile.data AS mobile1dataenabled,
	mobile.ip AS mobile1ipaddress,
	mobile.state AS mobile1state,
	mobile.simstate AS mobile1simstate,
	mobile.tx AS mobile1tx,
	mobile.rx AS mobile1rx,
	mobile2.rssi AS mobile2rssi,
	mobile2.carrier AS mobile2carrier,
	mobile2.data AS mobile2dataenabled,
	mobile2.ip AS mobile2ipaddress,
	mobile2.state AS mobile2state,
	mobile2.simstate AS mobile2simstate,
	mobile2.tx AS mobile2tx,
	mobile2.rx AS mobile2rx`

func legacyDeviceInfoQuery(database *gorm.DB, deviceID, customerID int) *gorm.DB {
	return database.Table("plugin_deviceinfo_deviceparams p").Select(legacyDeviceInfoColumns).
		Joins("LEFT JOIN plugin_deviceinfo_deviceparams_device main ON main.recordid = p.id").
		Joins("LEFT JOIN plugin_deviceinfo_deviceparams_wifi wifi ON wifi.recordid = p.id").
		Joins("LEFT JOIN plugin_deviceinfo_deviceparams_gps gps ON gps.recordid = p.id").
		Joins("LEFT JOIN plugin_deviceinfo_deviceparams_mobile mobile ON mobile.recordid = p.id").
		Joins("LEFT JOIN plugin_deviceinfo_deviceparams_mobile2 mobile2 ON mobile2.recordid = p.id").
		Where("p.deviceid = ? AND p.customerid = ?", deviceID, customerID)
}

type legacyDeviceInfoFilter struct {
	legacyTimeFilter
	DeviceNumber     string
	PageSize         int
	PageNum          int
	FixedInterval    int32
	UseFixedInterval bool
	Fields           []string
	Locale           string
}

func LegacyDeviceInfoHistory(export bool) func(*gin.Context, *gorm.DB, legacyConsoleAccount) {
	return func(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
		filter := legacyDeviceInfoFilter{PageSize: 50, PageNum: 1, FixedInterval: 86400, UseFixedInterval: true}
		if !decodeLegacyJSON(c, &filter) {
			return
		}
		device, err := legacyDeviceByNumber(database, user, filter.DeviceNumber)
		if err != nil {
			if export {
				c.Status(http.StatusInternalServerError)
			} else {
				legacyPublicResult(c, err, "legacy-device-info-history")
			}
			return
		}
		query := legacyDeviceInfoQuery(database, device.ID, user.CustomerID)
		if filter.UseFixedInterval {
			query = query.Where("p.ts >= ?", time.Now().UnixMilli()-int64(filter.FixedInterval)*1000)
		} else {
			query = filter.apply(query, "p.ts")
		}
		const order = "p.ts DESC, p.id DESC"
		if !export {
			writeLegacyPage[legacyDynamicDeviceInfo](c, query, order, filter.PageNum, filter.PageSize, "legacy-device-info-history")
			return
		}
		if len(filter.Fields) > 100 {
			c.Status(http.StatusBadRequest)
			return
		}
		rows, err := query.Order(order).Rows()
		if err != nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		defer rows.Close()
		c.Header("Content-Type", "application/octet-stream")
		c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": device.Number + ".csv"}))
		c.Header("Cache-Control", "no-store")
		russian := strings.EqualFold(strings.SplitN(filter.Locale, "_", 2)[0], "ru")
		header := []string{legacyDeviceInfoTranslation("title.time", russian, "Timestamp")}
		for _, name := range filter.Fields {
			header = append(header, legacyDeviceInfoTranslation("title.group."+name, russian, name))
		}
		streamLegacyCSV(c, rows, func(row *legacyDynamicDeviceInfo) []string {
			line := make([]string, len(header))
			if row.LatestUpdateTime != nil {
				line[0] = time.UnixMilli(*row.LatestUpdateTime).Format("02.01.2006 15:04:05")
			}
			data, _ := json.Marshal(row)
			var values map[string]json.RawMessage
			_ = json.Unmarshal(data, &values)
			for i, name := range filter.Fields {
				if !strings.HasPrefix(name, "latestUpdate") {
					line[i+1] = legacyDeviceInfoCSVValue(values[name], name, russian)
				}
			}
			return line
		}, database, header)
	}
}

func legacyDeviceInfoCSVValue(raw json.RawMessage, name string, russian bool) string {
	switch string(raw) {
	case "", "null":
		return ""
	case "true":
		return legacyDeviceInfoTranslation("boolean.true", russian, "Yes")
	case "false":
		return legacyDeviceInfoTranslation("boolean.false", russian, "No")
	}
	if raw[0] == '"' {
		var value string
		_ = json.Unmarshal(raw, &value)
		return legacyDeviceInfoTranslation("state."+name+"."+value, russian, value)
	}
	return string(raw)
}

func legacyDeviceInfoTranslation(key string, russian bool, fallback string) string {
	values, exists := legacyDeviceInfoTranslations[key]
	if !exists {
		return fallback
	}
	if russian {
		return values[1]
	}
	return values[0]
}

var legacyDeviceInfoTranslations = map[string][2]string{
	"boolean.true":                        {"yes", "да"},
	"boolean.false":                       {"no", "нет"},
	"title.group.deviceBatteryLevel":      {"Battery Charge", "Заряд батареи"},
	"title.group.deviceBatteryCharging":   {"Type of charge", "Тип зарядки"},
	"title.group.deviceIpAddress":         {"IP Address Used", "Используемый IP-адрес"},
	"title.group.deviceKeyguard":          {"Device protection is enabled", "Включена защита устройства"},
	"title.group.deviceRingVolume":        {"Ring Volume", "Уровень громкости звонка"},
	"title.group.deviceWifiEnabled":       {"Wi-Fi Enabled", "Включен Wi-Fi"},
	"title.group.deviceMobileDataEnabled": {"Mobile data enabled", "Включены мобильные данные"},
	"title.group.deviceGpsEnabled":        {"GPS Enabled", "Включен GPS"},
	"title.group.deviceBluetoothEnabled":  {"Bluetooth enabled", "Включен Bluetooth"},
	"title.group.wifiRssi":                {"Wi-Fi Signal Strength", "Уровень сигнала Wi-Fi"},
	"title.group.wifiSsid":                {"SSID", "SSID"},
	"title.group.wifiSecurity":            {"Network protection enabled", "Защита сети включена"},
	"title.group.wifiState":               {"Connection Status", "Статус соединения"},
	"title.group.wifiIpAddress":           {"IP address of the Wi-Fi connection", "IP адрес Wi-Fi соединения"},
	"title.group.wifiTx":                  {"Bytes transferred", "Байт передано"},
	"title.group.wifiRx":                  {"Bytes received", "Байт получено"},
	"title.group.gpsState":                {"Satellite Communication Status", "Состояние связи со спутниками"},
	"title.group.gpsLat":                  {"Latitude", "Широта"},
	"title.group.gpsLon":                  {"Longitude", "Долгота"},
	"title.group.gpsAlt":                  {"Height", "Высота"},
	"title.group.gpsSpeed":                {"Speed ​​(km / h)", "Скорость (км/ч)"},
	"title.group.gpsCourse":               {"Direction", "Направление"},
	"title.group.mobile1Rssi":             {"Cellular Signal Strength", "Уровень сигнала сотовой связи"},
	"title.group.mobile1Carrier":          {"Name of mobile operator", "Название сотового оператора"},
	"title.group.mobile1DataEnabled":      {"Data Transfer Enabled", "Передача данных включена"},
	"title.group.mobile1IpAddress":        {"IP address of the mobile connection", "IP-адрес мобильного соединения"},
	"title.group.mobile1State":            {"Mobile connection status", "Статус мобильного соединения"},
	"title.group.mobile1SimState":         {"SIM status", "Статус SIM-карты"},
	"title.group.mobile1Tx":               {"Bytes transferred", "Байт передано"},
	"title.group.mobile1Rx":               {"Bytes received", "Байт получено"},
	"title.group.mobile2Rssi":             {"Cellular Signal Strength", "Уровень сигнала сотовой связи"},
	"title.group.mobile2Carrier":          {"Name of mobile operator", "Название сотового оператора"},
	"title.group.mobile2DataEnabled":      {"Data Transfer Enabled", "Передача данных включена"},
	"title.group.mobile2IpAddress":        {"IP address of the mobile connection", "IP-адрес мобильного соединения"},
	"title.group.mobile2State":            {"Mobile connection status", "Статус мобильного соединения"},
	"title.group.mobile2SimState":         {"SIM status", "Статус SIM-карты"},
	"title.group.mobile2Tx":               {"Bytes transferred", "Байт передано"},
	"title.group.mobile2Rx":               {"Bytes received", "Байт получено"},
	"state.wifiState.inactive":            {"Wi-Fi disabled", "Wi-Fi отключен"},
	"state.wifiState.scanning":            {"Network Search", "Поиск сетей"},
	"state.wifiState.disconnected":        {"Connection failed", "Соединение не установлено"},
	"state.wifiState.connecting":          {"A connection is being established", "Устанавливается соединение"},
	"state.wifiState.connected":           {"Connection established", "Соединение установлено"},
	"state.gpsState.inactive":             {"GPS is disabled", "GPS отключен"},
	"state.gpsState.lost":                 {"GPS is on, but there is no signal from satellites", "GPS включен, но сигнала от спутников нет"},
	"state.gpsState.active":               {"GPS is on, there is a signal from satellites", "GPS включен, есть сигнал от спутников"},
	"state.mobile1State.inactive":         {"Data transmission via the mobile network is disabled", "Передача данных через мобильную сеть отключена"},
	"state.mobile1State.disconnected":     {"Data transfer is allowed, but no connection", "Передача данных разрешена, но соединение отсутствует"},
	"state.mobile1State.connected":        {"Mobile data transfer enabled", "Передача данных через мобильную сеть включена"},
	"state.mobile2State.inactive":         {"Data transmission via the mobile network is disabled", "Передача данных через мобильную сеть отключена"},
	"state.mobile2State.disconnected":     {"Data transfer is allowed, but no connection", "Передача данных разрешена, но соединение отсутствует"},
	"state.mobile2State.connected":        {"Mobile data transfer enabled", "Передача данных через мобильную сеть включена"},
	"state.mobile1SimState.unknown":       {"Status unknown", "Состояние неизвестно"},
	"state.mobile1SimState.absent":        {"No SIM card", "SIM-карта отсутствует"},
	"state.mobile1SimState.pinRequired":   {"PIN is required", "Требуется PIN-код"},
	"state.mobile1SimState.pukRequired":   {"Requires PUK code", "Требуется PUK-код"},
	"state.mobile1SimState.locked":        {"SIM card locked", "SIM-карта заблокирована"},
	"state.mobile1SimState.ready":         {"Ready", "Готова"},
	"state.mobile1SimState.notReady":      {"Not ready", "Не готова"},
	"state.mobile1SimState.disabled":      {"SIM card locked forever", "SIM-карта заблокирована навсегда"},
	"state.mobile1SimState.error":         {"Error reading SIM card", "Ошибка чтения SIM-карты"},
	"state.mobile1SimState.restricted":    {"Limited use", "Ограниченное использование"},
	"state.mobile2SimState.unknown":       {"Status unknown", "Состояние неизвестно"},
	"state.mobile2SimState.absent":        {"No SIM card", "SIM-карта отсутствует"},
	"state.mobile2SimState.pinRequired":   {"PIN is required", "Требуется PIN-код"},
	"state.mobile2SimState.pukRequired":   {"PUK code required", "Требуется PUK-код"},
	"state.mobile2SimState.locked":        {"SIM card locked", "SIM-карта заблокирована"},
	"state.mobile2SimState.ready":         {"Ready", "Готова"},
	"state.mobile2SimState.notReady":      {"Not ready", "Не готова"},
	"state.mobile2SimState.disabled":      {"SIM card locked forever", "SIM-карта заблокирована навсегда"},
	"state.mobile2SimState.error":         {"Error reading SIM card", "Ошибка чтения SIM-карты"},
	"state.mobile2SimState.restricted":    {"Limited use", "Ограниченное использование"},
	"title.time":                          {"Timestamp", "Время"},
}

type legacyDeviceStaticInfo struct {
	ID                       int                           `json:"id" gorm:"column:id"`
	DeviceNumber             *string                       `json:"deviceNumber" gorm:"column:devicenumber"`
	Description              *string                       `json:"description" gorm:"column:description"`
	ImeiRequired             *string                       `json:"imeiRequired" gorm:"column:imeirequired"`
	ImeiActual               *string                       `json:"imeiActual" gorm:"column:imeiactual"`
	PhoneNumberRequired      *string                       `json:"phoneNumberRequired" gorm:"column:phonenumberrequired"`
	PhoneNumberActual        *string                       `json:"phoneNumberActual" gorm:"column:phonenumberactual"`
	Model                    *string                       `json:"model" gorm:"column:model"`
	OsVersion                *string                       `json:"osVersion" gorm:"column:osversion"`
	BatteryLevel             *int                          `json:"batteryLevel" gorm:"column:batterylevel"`
	LatestUpdateTime         *int64                        `json:"latestUpdateTime" gorm:"column:latestupdatetime"`
	LatestUpdateInterval     *int64                        `json:"latestUpdateInterval" gorm:"column:latestupdateinterval"`
	LatestUpdateIntervalType *string                       `json:"latestUpdateIntervalType" gorm:"column:latestupdateintervaltype"`
	AdminPermission          *bool                         `json:"adminPermission" gorm:"column:adminpermission"`
	OverlapPermission        *bool                         `json:"overlapPermission" gorm:"column:overlappermission"`
	HistoryPermission        *bool                         `json:"historyPermission" gorm:"column:historypermission"`
	AccessibilityPermission  *bool                         `json:"accessibilityPermission" gorm:"column:accessibilitypermission"`
	LatestDynamicData        *legacyDynamicDeviceInfo      `json:"latestDynamicData" gorm:"-"`
	MdmMode                  *bool                         `json:"mdmMode" gorm:"column:mdmmode"`
	KioskMode                *bool                         `json:"kioskMode" gorm:"column:kioskmode"`
	LauncherType             *string                       `json:"launcherType" gorm:"column:launchertype"`
	LauncherPackage          *string                       `json:"launcherPackage" gorm:"column:launcherpackage"`
	DefaultLauncher          *bool                         `json:"defaultLauncher" gorm:"column:defaultlauncher"`
	Iccid                    *string                       `json:"iccid" gorm:"column:iccid"`
	Imsi                     *string                       `json:"imsi" gorm:"column:imsi"`
	Imei2                    *string                       `json:"imei2" gorm:"column:imei2"`
	Phone2                   *string                       `json:"phone2" gorm:"column:phone2"`
	Iccid2                   *string                       `json:"iccid2" gorm:"column:iccid2"`
	Imsi2                    *string                       `json:"imsi2" gorm:"column:imsi2"`
	Serial                   *string                       `json:"serial" gorm:"column:serial"`
	Cpu                      *string                       `json:"cpu" gorm:"column:cpu"`
	Groups                   []androidLookupItem           `json:"groups" gorm:"-"`
	Applications             []legacyDeviceInfoApplication `json:"applications" gorm:"-"`
}

type legacyDeviceInfoApplication struct {
	ApplicationName  *string `json:"applicationName" gorm:"column:applicationname"`
	ApplicationPkg   *string `json:"applicationPkg" gorm:"column:applicationpkg"`
	VersionInstalled *string `json:"versionInstalled" gorm:"column:versioninstalled"`
	VersionRequired  *string `json:"versionRequired" gorm:"column:versionrequired"`
}

func LegacyDeviceInfoDetails(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	var device legacyDeviceStaticInfo
	err := legacyDeviceScope(database, user).Select(`
		d.id, d.number AS devicenumber, d.description, d.lastupdate AS latestupdatetime,
		d.imei AS imeirequired, d.infojson ->> 'imei' AS imeiactual,
		d.phone AS phonenumberrequired, d.infojson ->> 'phone' AS phonenumberactual,
		d.infojson ->> 'model' AS model, d.infojson ->> 'androidVersion' AS osversion,
		d.infojson ->> 'batteryLevel' AS batterylevel, d.infojson ->> 'mdmMode' AS mdmmode,
		d.infojson ->> 'kioskMode' AS kioskmode, d.infojson ->> 'launcherType' AS launchertype,
		d.infojson ->> 'launcherPackage' AS launcherpackage, d.infojson ->> 'defaultLauncher' AS defaultlauncher,
		d.infojson ->> 'phone2' AS phone2, d.infojson ->> 'imei2' AS imei2, d.infojson ->> 'iccid' AS iccid,
		d.infojson ->> 'imsi' AS imsi, d.infojson ->> 'iccid2' AS iccid2, d.infojson ->> 'imsi2' AS imsi2,
		d.infojson ->> 'serial' AS serial, d.infojson ->> 'cpu' AS cpu,
		COALESCE((d.infojson -> 'permissions' ->> 0)::boolean, false) AS adminpermission,
		COALESCE((d.infojson -> 'permissions' ->> 1)::boolean, false) AS overlappermission,
		COALESCE((d.infojson -> 'permissions' ->> 2)::boolean, false) AS historypermission,
		COALESCE((d.infojson -> 'permissions' ->> 3)::boolean, false) AS accessibilitypermission`).
		Where("d.number = ?", c.Param("deviceNumber")).Take(&device).Error
	if err != nil {
		legacyPublicResult(c, err, "legacy-device-info-details")
		return
	}
	device.Groups = make([]androidLookupItem, 0)
	err = database.Table("groups g").Joins("JOIN devicegroups dg ON dg.groupid = g.id").
		Select("g.id, g.name").Where("g.customerid = ? AND dg.deviceid = ?", user.CustomerID, device.ID).
		Order("g.name").Find(&device.Groups).Error
	if err != nil {
		legacyPublicResult(c, err, "legacy-device-info-details")
		return
	}
	var dynamic legacyDynamicDeviceInfo
	err = legacyDeviceInfoQuery(database, device.ID, user.CustomerID).Order("p.ts DESC, p.id DESC").Take(&dynamic).Error
	if err == nil {
		dynamic.LatestUpdateInterval, dynamic.LatestUpdateIntervalType = legacyLatestUpdateInterval(dynamic.LatestUpdateTime)
		device.LatestDynamicData = &dynamic
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		legacyPublicResult(c, err, "legacy-device-info-details")
		return
	}
	device.LatestUpdateInterval, device.LatestUpdateIntervalType = legacyLatestUpdateInterval(device.LatestUpdateTime)
	device.Applications = make([]legacyDeviceInfoApplication, 0)
	err = database.Raw(`SELECT DISTINCT ON (a.pkg) a.name AS applicationname, a.pkg AS applicationpkg,
		v.version AS versionrequired, installed.app ->> 'version' AS versioninstalled
		FROM devices d JOIN configurationapplications ca ON ca.configurationid = d.configurationid AND NOT ca.remove
		JOIN applicationversions v ON v.id = ca.applicationversionid
		JOIN applications a ON a.id = v.applicationid
		JOIN customers owner ON owner.id = a.customerid
		LEFT JOIN LATERAL (
			SELECT app FROM jsonb_array_elements(CASE WHEN jsonb_typeof(d.infojson -> 'applications') = 'array'
				THEN d.infojson -> 'applications' ELSE '[]'::jsonb END) app
			WHERE app ->> 'pkg' = a.pkg LIMIT 1
		) installed ON true
		WHERE d.id = ? AND d.customerid = ? AND (a.customerid = d.customerid OR owner.master)
			AND a.type = 'app' AND (NOT a.system OR installed.app ->> 'version' IS NOT NULL)
		ORDER BY a.pkg, owner.master, ca.id`, device.ID, user.CustomerID).Scan(&device.Applications).Error
	if err != nil {
		legacyPublicResult(c, err, "legacy-device-info-details")
		return
	}
	slices.SortStableFunc(device.Applications, func(a, b legacyDeviceInfoApplication) int {
		return strings.Compare(legacyOptionalText(a.ApplicationName), legacyOptionalText(b.ApplicationName))
	})
	legacyPublicData(c, device)
}

func legacyOptionalText(value *string) string {
	if value != nil {
		return *value
	}
	return ""
}

func legacyLatestUpdateInterval(stamp *int64) (*int64, *string) {
	if stamp == nil || *stamp == 0 {
		return nil, nil
	}
	elapsed := time.Now().UnixMilli() - *stamp
	for _, unit := range []struct {
		Millis int64
		Name   string
	}{
		{86400000, "day"}, {3600000, "hour"}, {60000, "min"},
	} {
		if elapsed >= unit.Millis || unit.Millis == 60000 {
			value := elapsed / unit.Millis
			return &value, &unit.Name
		}
	}
	return nil, nil
}

func LegacyDeviceInfoLookup(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "0"))
	if err != nil || limit < 0 || limit > 10000 {
		c.Status(http.StatusBadRequest)
		return
	}
	writeLegacyLookupRows[legacyDeviceLookupRow](c, legacyDeviceLookupQuery(database, user, c.Query("filter"), limit), "legacy-device-info-lookup")
}
