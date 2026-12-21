package handlers

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type legacyDeviceSearch struct {
	androidDeviceSearchRequest
	legacyTimeFilter
	FastSearch          bool
	ImeiChanged         bool
	GroupID             int
	ConfigurationID     int
	OnlineEarlierMillis *int64
	OnlineLaterMillis   *int64
	EnrollmentDateFrom  *legacyMillis
	EnrollmentDateTo    *legacyMillis
	MDMMode             *bool
	KioskMode           *bool
	AndroidVersion      *string
	LauncherVersion     *string
	InstallationStatus  *string
}

func legacyDeviceListQuery(database *gorm.DB, user legacyConsoleAccount) *gorm.DB {
	return legacyDeviceScope(database, user).
		Joins("JOIN configurations c ON c.id = d.configurationid AND c.customerid = d.customerid").
		Joins("LEFT JOIN applicationversions av ON av.id = c.mainappid").
		Joins("LEFT JOIN applications a ON a.id = av.applicationid").
		Joins("LEFT JOIN devicestatuses s ON s.deviceid = d.id")
}

func (filter legacyDeviceSearch) query(database *gorm.DB, user legacyConsoleAccount) *gorm.DB {
	query := legacyDeviceListQuery(database, user)
	if filter.Value != "" {
		if filter.FastSearch {
			query = query.Where("(d.number = ? OR d.fastsearch = ?)", filter.Value, filter.Value)
		} else {
			value := "%" + filter.Value + "%"
			columns := []string{"d.number", "d.description", "d.imei", "d.phone", "d.publicip", "d.custom1", "d.custom2", "d.custom3", "d.oldnumber", "c.name",
				"d.infojson ->> 'imei'", "d.infojson ->> 'phone'", "d.infojson ->> 'model'", "d.infojson ->> 'serial'"}
			filterSQL := make([]string, 0, len(columns)+1)
			args := make([]any, 0, len(columns)+1)
			for _, column := range columns {
				filterSQL = append(filterSQL, column+" ILIKE ?")
				args = append(args, value)
			}
			filterSQL = append(filterSQL, "EXISTS (SELECT 1 FROM devicegroups fg JOIN groups g ON g.id = fg.groupid AND g.customerid = d.customerid WHERE fg.deviceid = d.id AND g.name ILIKE ?)")
			args = append(args, value)
			query = query.Where("("+strings.Join(filterSQL, " OR ")+")", args...)
		}
	}
	if filter.GroupID > 0 {
		query = query.Where("EXISTS (SELECT 1 FROM devicegroups fg JOIN groups g ON g.id = fg.groupid AND g.customerid = d.customerid WHERE fg.deviceid = d.id AND g.id = ?)", filter.GroupID)
	}
	if filter.ConfigurationID > 0 {
		query = query.Where("d.configurationid = ?", filter.ConfigurationID)
	}
	if filter.ImeiChanged {
		query = query.Where("d.imeiupdatets > ?", time.Now().Add(-time.Hour).UnixMilli())
	}
	query = filter.legacyTimeFilter.apply(query, "d.lastupdate")
	query = (legacyTimeFilter{DateFrom: filter.EnrollmentDateFrom, DateTo: filter.EnrollmentDateTo}).apply(query, "d.enrolltime")
	now := time.Now().UnixMilli()
	for expression, duration := range map[string]*int64{"d.lastupdate <= ?": filter.OnlineEarlierMillis, "d.lastupdate >= ?": filter.OnlineLaterMillis} {
		if duration != nil {
			query = query.Where(expression, now-*duration)
		}
	}
	for expression, value := range map[string]*bool{"d.infojson ->> 'mdmMode' = ?": filter.MDMMode, "d.infojson ->> 'kioskMode' = ?": filter.KioskMode} {
		if value != nil {
			query = query.Where(expression, fmt.Sprint(*value))
		}
	}
	for expression, value := range map[string]*string{"d.infojson ->> 'androidVersion' = ?": filter.AndroidVersion,
		"mdm_device_launcher_version(a.pkg, d.info) = ?": filter.LauncherVersion, "s.applicationsstatus = ?": filter.InstallationStatus} {
		if value != nil {
			query = query.Where(expression, *value)
		}
	}
	return query
}

func legacyDeviceListRows(database *gorm.DB, user legacyConsoleAccount, ids []int) ([]androidDeviceSearchRow, error) {
	var rows []androidDeviceSearchRow
	err := legacyDeviceListQuery(database, user).Select(`d.id, d.number, d.description, d.lastupdate, d.configurationid, c.name AS configname, c.qrcodekey AS configqrcodekey, d.info, d.infojson, d.imei, d.phone, d.publicip, d.enrolltime, d.custom1, d.custom2, d.custom3, d.oldnumber, a.pkg AS launcherpkg, av.version AS launcherversion, g.id AS groupid, g.name AS groupname`).
		Joins("LEFT JOIN devicegroups dg ON dg.deviceid = d.id").
		Joins("LEFT JOIN groups g ON g.id = dg.groupid AND g.customerid = d.customerid").
		Where("d.id IN (?)", ids).Order("g.name, g.id").Find(&rows).Error
	return rows, err
}

func LegacyDeviceByNumber(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	device, err := legacyDeviceByNumber(database, user, c.Param("number"))
	if err != nil {
		legacyPublicResult(c, err, "legacy-device-by-number")
		return
	}
	rows, err := legacyDeviceListRows(database, user, []int{device.ID})
	if err != nil || len(rows) == 0 {
		if err == nil {
			err = gorm.ErrRecordNotFound
		}
		legacyPublicResult(c, err, "legacy-device-by-number")
		return
	}
	legacyPublicData(c, buildAndroidDeviceListResponse(rows).Devices.Items[0])
}

func LegacySearchDevices(baseURL string) func(*gin.Context, *gorm.DB, legacyConsoleAccount) {
	return func(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
		filter := legacyDeviceSearch{androidDeviceSearchRequest: androidDeviceSearchRequest{PageNum: 1, PageSize: 50, SortDir: "asc"}}
		if !decodeLegacyJSON(c, &filter) {
			return
		}
		if filter.PageNum < 1 || filter.PageNum > 1000000 || filter.PageSize < 0 || filter.PageSize > 10000 {
			c.Status(http.StatusBadRequest)
			return
		}
		query := filter.query(database, user)
		var total int64
		if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
			legacyPublicResult(c, err, "legacy-device-search")
			return
		}
		var ids []int
		err := query.Order(legacyDeviceSort(filter.SortBy, filter.SortDir)).Offset((filter.PageNum-1)*filter.PageSize).Limit(filter.PageSize).Pluck("d.id", &ids).Error
		if err != nil {
			legacyPublicResult(c, err, "legacy-device-search")
			return
		}
		rows, err := legacyDeviceListRows(database, user, ids)
		if err != nil {
			legacyPublicResult(c, err, "legacy-device-search")
			return
		}
		list := buildAndroidDeviceListResponse(rows)
		byID := make(map[int]androidDeviceView, len(list.Devices.Items))
		for _, device := range list.Devices.Items {
			byID[int(device.ID)] = device
		}
		list.Devices.Items = list.Devices.Items[:0]
		for _, id := range ids {
			if device, exists := byID[id]; exists {
				list.Devices.Items = append(list.Devices.Items, device)
			}
		}
		list.Devices.TotalItemsCount = total
		configurations := map[string]any{}
		for key, config := range list.Configurations {
			data, err := legacyListConfiguration(database, int(config.ID), user.CustomerID, baseURL)
			if err != nil {
				legacyPublicResult(c, err, "legacy-device-search-configurations")
				return
			}
			configurations[key] = data
		}
		legacyPublicData(c, gin.H{"devices": list.Devices, "configurations": configurations})
	}
}

func legacyDeviceSort(key, direction string) string {
	expressions := map[string]string{
		"STATUS":           "CASE WHEN d.lastupdate > extract(epoch FROM now()) * 1000 - 1200000 THEN 1 WHEN d.lastupdate > extract(epoch FROM now()) * 1000 - 7200000 THEN 2 ELSE 3 END",
		"MODEL":            "lower(d.infojson ->> 'model')",
		"PERMISSIONS":      "mdm_device_permissions_index(d.info)",
		"INSTALLATIONS":    "COALESCE(s.applicationsstatus, 'FAILURE')",
		"FILES":            "COALESCE(s.configfilesstatus, 'OTHER')",
		"GROUP":            "(SELECT MIN(lower(g.name)) FROM devicegroups dg JOIN groups g ON g.id = dg.groupid WHERE dg.deviceid = d.id AND g.customerid = d.customerid)",
		"LAUNCHER_VERSION": "mdm_device_launcher_version(a.pkg, d.info)",
		"BATTERY_LEVEL":    "lpad(COALESCE(d.infojson ->> 'batteryLevel', '0'), 3, '0')",
		"DEFAULT_LAUNCHER": "COALESCE(d.infojson ->> 'defaultLauncher', 'unknown')",
		"MDM_MODE":         "d.infojson ->> 'mdmMode'",
		"KIOSK_MODE":       "d.infojson ->> 'kioskMode'",
		"PUBLICIP":         "d.publicip",
		"CUSTOM1":          "lower(d.custom1)",
		"CUSTOM2":          "lower(d.custom2)",
		"CUSTOM3":          "lower(d.custom3)",
	}
	if key == "" {
		return "LOWER(d.number), d.id"
	}
	if expression := expressions[key]; expression != "" {
		order := " ASC"
		if strings.EqualFold(direction, "desc") {
			order = " DESC"
		}
		return expression + order + ", LOWER(d.number), d.id"
	}
	return androidDeviceSortExpr(key, direction) + ", d.id"
}

func legacyListConfiguration(database *gorm.DB, id, customerID int, baseURL string) (gin.H, error) {
	var config struct {
		ID         int
		Name       string
		QRCodeKey  *string
		Permissive *bool
	}
	err := database.Table("configurations").Select("id, name, permissive, CASE WHEN mainappid > 0 AND eventreceivingcomponent <> '' THEN qrcodekey END AS qr_code_key").
		Where("id = ? AND customerid = ?", id, customerID).Take(&config).Error
	if err != nil {
		return nil, err
	}
	var apps []struct {
		ID          int
		Name        string
		Pkg         string
		Version     *string
		URL         *string
		Selected    bool
		SkipVersion bool
		Action      int
	}
	err = database.Raw(`SELECT a.id, a.name, a.pkg, v.version, COALESCE(v.url, v.urlarm64, v.urlarmeabi) AS url, ca.id IS NOT NULL AS selected, COALESCE(cap.skipversioncheck, false) AS skip_version, COALESCE(ca.action, 0) AS action FROM applications a JOIN customers owner ON owner.id = a.customerid JOIN applicationversions v ON v.applicationid = a.id LEFT JOIN configurationapplications ca ON ca.applicationversionid = v.id AND ca.configurationid = ? LEFT JOIN configurationapplicationparameters cap ON cap.applicationid = a.id AND cap.configurationid = ? WHERE a.type = 'app' AND (a.customerid = ? OR owner.master AND NOT EXISTS (SELECT 1 FROM applications local JOIN applicationversions lv ON lv.applicationid = local.id WHERE local.customerid = ? AND local.pkg = a.pkg AND lv.version = v.version)) AND (v.id = a.latestversion OR ca.id IS NOT NULL) ORDER BY a.name, a.id, v.id`, id, id, customerID, customerID).Scan(&apps).Error
	if err != nil {
		return nil, err
	}
	applications := make([]gin.H, 0, len(apps))
	for _, app := range apps {
		applications = append(applications, gin.H{"id": app.ID, "name": app.Name, "pkg": app.Pkg, "version": app.Version,
			"url": app.URL, "selected": app.Selected, "skipVersion": app.SkipVersion, "action": app.Action})
	}
	var files []struct {
		Path       *string `json:"path,omitempty"`
		Remove     bool    `json:"remove"`
		LastUpdate *int64  `json:"lastUpdate,omitempty"`
	}
	files = make([]struct {
		Path       *string `json:"path,omitempty"`
		Remove     bool    `json:"remove"`
		LastUpdate *int64  `json:"lastUpdate,omitempty"`
	}, 0)
	err = database.Raw(`SELECT COALESCE(cf.devicepath, f.devicepath) AS path, cf.remove, f.uploadtime AS last_update
		FROM configurationfiles cf LEFT JOIN uploadedfiles f ON f.id = cf.fileid AND f.customerid = ?
		WHERE cf.configurationid = ? ORDER BY cf.id`, customerID, id).Scan(&files).Error
	if err != nil {
		return nil, err
	}
	result := gin.H{"id": config.ID, "name": config.Name, "permissiveMode": config.Permissive, "applications": applications, "files": files}
	if config.QRCodeKey != nil {
		result["qrCodeKey"], result["baseUrl"] = *config.QRCodeKey, baseURL
	}
	return result, nil
}
