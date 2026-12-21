package handlers

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type legacyConsoleApplication struct {
	ID                 int               `json:"id"`
	Name               string            `json:"name"`
	Pkg                string            `json:"pkg"`
	Version            *string           `json:"version"`
	VersionCode        int               `json:"versionCode" gorm:"column:versioncode"`
	Arch               *string           `json:"arch"`
	URL                *string           `json:"url"`
	Split              bool              `json:"split"`
	URLArmeabi         *string           `json:"urlArmeabi" gorm:"column:urlarmeabi"`
	URLArm64           *string           `json:"urlArm64" gorm:"column:urlarm64"`
	ShowIcon           bool              `json:"showIcon" gorm:"column:showicon"`
	UseKiosk           bool              `json:"useKiosk" gorm:"column:usekiosk"`
	System             bool              `json:"system"`
	Configurations     []json.RawMessage `json:"configurations" gorm:"-"`
	LatestVersion      *int              `json:"latestVersion" gorm:"column:latestversion"`
	RunAfterInstall    bool              `json:"runAfterInstall" gorm:"column:runafterinstall"`
	RunAtBoot          bool              `json:"runAtBoot" gorm:"column:runatboot"`
	SkipVersion        bool              `json:"skipVersion" gorm:"column:skipversion"`
	IconText           *string           `json:"iconText" gorm:"column:icontext"`
	Type               *string           `json:"type"`
	IconID             *int              `json:"iconId" gorm:"column:iconid"`
	Icon               *string           `json:"icon"`
	ScreenOrder        *int              `json:"screenOrder" gorm:"column:screenorder"`
	KeyCode            *int              `json:"keyCode" gorm:"column:keycode"`
	Bottom             bool              `json:"bottom"`
	LongTap            bool              `json:"longTap" gorm:"column:longtap"`
	Intent             *string           `json:"intent"`
	Remove             bool              `json:"remove"`
	Selected           bool              `json:"selected"`
	CustomerID         int               `json:"customerId" gorm:"column:customerid"`
	CustomerName       *string           `json:"customerName" gorm:"column:customername"`
	CommonApplication  bool              `json:"commonApplication" gorm:"column:commonapplication"`
	Common             bool              `json:"common" gorm:"-"`
	DeletionProhibited bool              `json:"deletionProhibited" gorm:"column:deletionprohibited"`
	Outdated           bool              `json:"outdated"`
	LatestVersionText  *string           `json:"latestVersionText" gorm:"column:latestversiontext"`
	UsedVersionID      *int              `json:"usedVersionId" gorm:"column:usedversionid"`
	FilePath           *string           `json:"filePath" gorm:"column:filepath"`
	Action             int               `json:"action"`
}

const legacyApplicationTenantCatalog = `(a.customerid = @customer OR owner.master AND NOT EXISTS (
	SELECT 1 FROM applications local
	JOIN applicationversions local_version ON local_version.applicationid = local.id
	WHERE local.customerid = @customer AND local.pkg = a.pkg AND local_version.version = v.version
))`

func legacyApplicationCatalog(database *gorm.DB) *gorm.DB {
	return database.Table("applications a").
		Joins("JOIN customers owner ON owner.id = a.customerid").
		Joins("JOIN applicationversions v ON v.id = a.latestversion AND v.applicationid = a.id").
		Select(`a.*, v.version, v.versioncode, v.url, v.split, v.urlarmeabi, v.urlarm64,
			owner.name AS customername, owner.master AS commonapplication,
			a.latestversion AS usedversionid, EXISTS (
				SELECT 1 FROM applicationversions used
				JOIN configurationapplications ca ON ca.applicationversionid = used.id
				WHERE used.applicationid = a.id
			) AS deletionprohibited`)
}

func legacyApplicationRows(c *gin.Context, query *gorm.DB, detail bool) {
	applications := make([]legacyConsoleApplication, 0)
	if err := query.Find(&applications).Error; err != nil {
		legacyPublicResult(c, err, "legacy-application-catalog")
		return
	}
	for i := range applications {
		applications[i].Configurations = []json.RawMessage{}
		applications[i].Common = applications[i].CommonApplication
	}
	if detail {
		var application *legacyConsoleApplication
		if len(applications) != 0 {
			application = &applications[0]
		}
		legacyPublicData(c, application)
		return
	}
	legacyPublicData(c, applications)
}

func LegacyApplicationSearch(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	query := legacyApplicationCatalog(database).Where(legacyApplicationTenantCatalog, sql.Named("customer", user.CustomerID))
	legacyApplicationRows(c, legacyFilterApplicationName(c, query).Order("a.name"), false)
}

func LegacyAdminApplicationSearch(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	if !user.SuperAdmin {
		androidSyncResponse(c, "error.permission.denied")
		return
	}
	legacyApplicationRows(c, legacyFilterApplicationName(c, legacyApplicationCatalog(database)).Order("a.name"), false)
}

func legacyFilterApplicationName(c *gin.Context, query *gorm.DB) *gorm.DB {
	if filter := c.Param("value"); filter != "" {
		pattern := "%" + filter + "%"
		query = query.Where("(a.name ILIKE ? OR a.pkg ILIKE ?)", pattern, pattern)
	}
	return query
}

func parseLegacyRouteID(c *gin.Context, name string) (int, bool) {
	id, err := strconv.ParseInt(c.Param(name), 10, 32)
	if err != nil {
		c.Status(http.StatusNotFound)
		return 0, false
	}
	return int(id), true
}

func LegacyApplicationDetails(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	id, ok := parseLegacyRouteID(c, "id")
	if !ok {
		return
	}
	query := legacyApplicationCatalog(database).Where("a.id = ?", id).
		Where("(a.customerid = ? OR owner.master OR ?)", user.CustomerID, user.SuperAdmin)
	legacyApplicationRows(c, query, true)
}

func LegacyApplicationAutocomplete(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	filter, err := legacyLookupFilter(c)
	if err != nil {
		legacyPublicResult(c, err, "legacy-application-autocomplete")
		return
	}
	pattern := "%" + strings.TrimFunc(filter, func(r rune) bool { return r <= ' ' }) + "%"
	query := database.Table("applications a").Select("a.id, a.pkg AS name").
		Joins("JOIN customers owner ON owner.id = a.customerid").
		Where("(a.customerid = ? OR owner.master) AND a.pkg ILIKE ?", user.CustomerID, pattern).
		Order("a.id").Limit(10)
	writeLegacyLookupRows[androidLookupItem](c, query, "legacy-application-autocomplete")
}

type legacyConsoleApplicationVersion struct {
	ID                 int     `json:"id"`
	ApplicationID      int     `json:"applicationId" gorm:"column:applicationid"`
	Version            string  `json:"version"`
	VersionCode        int     `json:"versionCode" gorm:"column:versioncode"`
	URL                *string `json:"url"`
	Split              bool    `json:"split"`
	URLArmeabi         *string `json:"urlArmeabi" gorm:"column:urlarmeabi"`
	URLArm64           *string `json:"urlArm64" gorm:"column:urlarm64"`
	DeletionProhibited bool    `json:"deletionProhibited" gorm:"column:deletionprohibited"`
	CommonApplication  bool    `json:"commonApplication" gorm:"column:commonapplication"`
	System             bool    `json:"system"`
	Type               *string `json:"type"`
	APKHash            *string `json:"apkHash" gorm:"column:apkhash"`
	Arch               *string `json:"arch"`
	FilePath           *string `json:"filePath"`
}

func LegacyApplicationVersions(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	id, ok := parseLegacyRouteID(c, "id")
	if !ok {
		return
	}
	versions := make([]legacyConsoleApplicationVersion, 0)
	err := database.Table("applicationversions v").
		Joins("JOIN applications a ON a.id = v.applicationid").
		Joins("JOIN customers owner ON owner.id = a.customerid").
		Where("a.id = ? AND (a.customerid = ? OR owner.master)", id, user.CustomerID).
		Select(`v.id, v.applicationid, v.version, v.versioncode, v.url, v.split, v.urlarmeabi, v.urlarm64, v.apkhash,
			owner.master AS commonapplication, a.system, a.type,
			(COUNT(*) OVER () = 1 OR EXISTS (
				SELECT 1 FROM configurationapplications ca WHERE ca.applicationversionid = v.id
			)) AS deletionprohibited`).
		Order("mdm_app_version_comparison_index(v.version) DESC").Find(&versions).Error
	if err != nil {
		legacyPublicResult(c, err, "legacy-application-versions")
		return
	}
	if len(versions) == 0 {
		androidSyncResponse(c, "error.internal.server")
		return
	}
	legacyPublicData(c, versions)
}

func LegacyConfigurationApplications(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	id, ok := parseLegacyRouteID(c, "id")
	if !ok {
		return
	}
	var accessible int64
	if err := legacyConfigurationSearchQuery(database, user, "").Where("cfg.id = ?", id).Count(&accessible).Error; err != nil {
		legacyPublicResult(c, err, "legacy-configuration-applications")
		return
	}
	if accessible == 0 {
		androidSyncResponse(c, "error.permission.denied")
		return
	}

	query := database.Table("applications a").
		Joins("JOIN customers owner ON owner.id = a.customerid").
		Joins("JOIN applicationversions latest ON latest.id = a.latestversion AND latest.applicationid = a.id").
		Joins("JOIN applicationversions v ON v.applicationid = a.id").
		Joins("LEFT JOIN configurationapplications ca ON ca.applicationversionid = v.id AND ca.configurationid = ?", id).
		Joins("LEFT JOIN configurationapplicationparameters cap ON cap.applicationid = a.id AND cap.configurationid = ?", id).
		Where(legacyApplicationTenantCatalog, sql.Named("customer", user.CustomerID)).
		Where("(ca.id IS NOT NULL OR v.id = a.latestversion)").
		Select(`a.id, a.name, a.pkg, a.runafterinstall, a.runatboot, a.type, a.icontext, a.iconid,
			v.version, v.url, v.split, v.urlarmeabi, v.urlarm64, ca.applicationversionid AS usedversionid,
			a.system, a.customerid, a.latestversion, a.intent, latest.version AS latestversiontext,
			(ca.id IS NOT NULL) AS selected, (ca.id IS NOT NULL AND a.latestversion <> v.id) AS outdated,
			owner.master AS commonapplication, COALESCE(ca.remove, false) AS remove,
			CASE WHEN ca.id IS NOT NULL THEN ca.showicon ELSE a.showicon END AS showicon, a.usekiosk,
			ca.action, ca.screenorder, ca.keycode, ca.bottom, ca.longtap, cap.skipversioncheck AS skipversion`)
	legacyApplicationRows(c, query, false)
}

type LegacyApplicationConfigurationLink struct {
	ID                *int   `json:"id"`
	CustomerID        int    `json:"customerId" gorm:"column:customerid"`
	ConfigurationID   int    `json:"configurationId" gorm:"column:configurationid"`
	ConfigurationName string `json:"configurationName" gorm:"column:configurationname"`
	ApplicationID     int    `json:"applicationId" gorm:"column:applicationid"`
	ApplicationName   string `json:"applicationName" gorm:"column:applicationname"`
	ShowIcon          *bool  `json:"showIcon" gorm:"column:showicon"`
	ScreenOrder       *int   `json:"screenOrder" gorm:"column:screenorder"`
	KeyCode           *int   `json:"keyCode" gorm:"column:keycode"`
	Bottom            bool   `json:"bottom"`
	LongTap           bool   `json:"longTap" gorm:"column:longtap"`
	Remove            bool   `json:"remove"`
	Action            int    `json:"action"`
}

type legacyApplicationLink struct {
	LegacyApplicationConfigurationLink
	UseKiosk           bool    `json:"useKiosk" gorm:"column:usekiosk"`
	Outdated           bool    `json:"outdated"`
	LatestVersionText  *string `json:"latestVersionText" gorm:"column:latestversiontext"`
	CurrentVersionText *string `json:"currentVersionText" gorm:"column:currentversiontext"`
	Notify             bool    `json:"notify"`
}

type legacyApplicationVersionLink struct {
	LegacyApplicationConfigurationLink
	UseKiosk             bool `json:"useKiosk" gorm:"column:usekiosk"`
	ApplicationVersionID int  `json:"applicationVersionId" gorm:"column:applicationversionid"`
	VersionText          int  `json:"versionText" gorm:"column:versiontext"`
}

const legacyApplicationLinkColumns = `ca.id, cfg.id AS configurationid, cfg.name AS configurationname,
	cfg.customerid, a.id AS applicationid, a.name AS applicationname, a.usekiosk,
	COALESCE(ca.remove, false) AS remove`

func LegacyApplicationConfigurations(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	applicationID, ok := parseLegacyRouteID(c, "id")
	if !ok {
		return
	}
	var accessible int64
	err := legacyApplicationCatalog(database).Where("a.id = ? AND (a.customerid = ? OR owner.master)", applicationID, user.CustomerID).
		Count(&accessible).Error
	if err != nil {
		legacyPublicResult(c, err, "legacy-application-configurations")
		return
	}
	if accessible == 0 {
		androidSyncResponse(c, "error.permission.denied")
		return
	}
	query := legacyConfigurationSearchQuery(database, user, "").
		Joins("JOIN applications a ON a.id = ?", applicationID).
		Joins("LEFT JOIN applicationversions latest ON latest.id = a.latestversion AND latest.applicationid = a.id").
		Joins("LEFT JOIN configurationapplications ca ON ca.configurationid = cfg.id AND ca.applicationid = a.id").
		Joins("LEFT JOIN applicationversions current_version ON current_version.id = ca.applicationversionid AND current_version.applicationid = a.id").
		Where("(a.customerid = cfg.customerid OR EXISTS (SELECT 1 FROM customers owner WHERE owner.id = a.customerid AND owner.master))").
		Select(legacyApplicationLinkColumns + `, COALESCE(ca.showicon, a.showicon) AS showicon, ca.screenorder, ca.keycode,
			ca.bottom, ca.longtap, COALESCE(ca.action, 0) AS action, latest.version AS latestversiontext,
			current_version.version AS currentversiontext,
			(ca.id IS NOT NULL AND a.latestversion IS DISTINCT FROM ca.applicationversionid) AS outdated`)
	// The configurations lookup sorts by the original name. Links sort by its lowercase form.
	query = query.Order(clause.OrderByColumn{Column: clause.Column{Name: "LOWER(cfg.name)", Raw: true}, Reorder: true})
	writeLegacyLookupRows[legacyApplicationLink](c, query, "legacy-application-configurations")
}

func LegacyApplicationVersionConfigurations(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	versionID, ok := parseLegacyRouteID(c, "id")
	if !ok {
		return
	}
	var accessible int64
	err := database.Table("applicationversions v").
		Joins("JOIN applications a ON a.id = v.applicationid").
		Joins("JOIN customers owner ON owner.id = a.customerid").
		Where("v.id = ? AND (a.customerid = ? OR owner.master)", versionID, user.CustomerID).Count(&accessible).Error
	if err != nil {
		legacyPublicResult(c, err, "legacy-version-configurations")
		return
	}
	if accessible == 0 {
		androidSyncResponse(c, "error.internal.server")
		return
	}
	query := legacyConfigurationSearchQuery(database, user, "").
		Joins("JOIN applicationversions v ON v.id = ?", versionID).
		Joins("JOIN applications a ON a.id = v.applicationid").
		Joins("JOIN customers owner ON owner.id = a.customerid").
		Joins("LEFT JOIN configurationapplications ca ON ca.configurationid = cfg.id AND ca.applicationversionid = v.id").
		Joins("LEFT JOIN configurationapplications prev ON prev.configurationid = cfg.id AND prev.applicationid = a.id AND prev.action = 1").
		Where("(a.customerid = cfg.customerid OR owner.master)").
		Select(legacyApplicationLinkColumns + `, COALESCE(ca.showicon, prev.showicon, a.showicon) AS showicon,
			COALESCE(ca.screenorder, prev.screenorder) AS screenorder, COALESCE(ca.keycode, prev.keycode) AS keycode,
			COALESCE(ca.bottom, prev.bottom, false) AS bottom, COALESCE(ca.longtap, prev.longtap, false) AS longtap,
			COALESCE(ca.action, prev.action, 0) AS action, v.id AS applicationversionid, v.id AS versiontext`).
		Order(clause.OrderByColumn{Column: clause.Column{Name: "LOWER(cfg.name)", Raw: true}, Reorder: true})
	writeLegacyLookupRows[legacyApplicationVersionLink](c, query, "legacy-version-configurations")
}
