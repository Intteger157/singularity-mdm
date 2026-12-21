package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type legacyConfigurationFileLink struct {
	ID                 int
	ConfigurationID    int
	FileID             *int
	DevicePath         *string
	OverrideDevicePath bool
	Remove             bool
}

type legacyConfigurationUsage struct {
	ID               int
	ConfigurationID  int
	ApplicationID    int
	SkipVersionCheck bool
}

func legacyReadConfiguration(database *gorm.DB, user legacyConsoleAccount, id int, baseURL string) (legacyConfigurationSearchRow, error) {
	var configuration legacyConfigurationSearchRow
	err := legacyConfigurationSearchQuery(database, user, "").Select("cfg.*, ?::text AS base_url", baseURL).
		Where("cfg.id = ?", id).Take(&configuration).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return configuration, errLegacyConsoleScope
	}
	if err != nil {
		return configuration, err
	}
	configuration.Applications = []json.RawMessage{}
	for _, relation := range []struct {
		dest  *[]json.RawMessage
		query string
		args  []any
	}{
		{&configuration.ApplicationSettings, "SELECT jsonb_build_object('id', s.id, 'applicationId', s.applicationid, 'name', s.name, 'type', s.type, 'value', s.value, 'comment', s.comment, 'lastUpdate', s.lastupdate, 'readonly', s.readonly, 'extRefId', s.extrefid, 'variable', s.variable, 'applicationPkg', a.pkg, 'applicationName', a.name, 'extRefName', NULL) FROM configurationapplicationsettings s JOIN applications a ON a.id = s.applicationid JOIN customers owner ON owner.id = a.customerid WHERE s.extrefid = ? AND (a.customerid = ? OR owner.master) ORDER BY s.id", []any{id, user.CustomerID}},
		{&configuration.ApplicationUsageParameters, "SELECT jsonb_build_object('id', p.id, 'configurationId', p.configurationid, 'applicationId', p.applicationid, 'skipVersionCheck', p.skipversioncheck) FROM configurationapplicationparameters p JOIN applications a ON a.id = p.applicationid JOIN customers owner ON owner.id = a.customerid WHERE p.configurationid = ? AND (a.customerid = ? OR owner.master) ORDER BY p.id", []any{id, user.CustomerID}},
		{&configuration.Files, `SELECT jsonb_build_object('id', cf.id, 'configurationId', cf.configurationid, 'description', f.description, 'devicePath', COALESCE(cf.devicepath, f.devicepath), 'overrideDevicePath', cf.devicepath IS NOT NULL, 'externalUrl', CASE WHEN f.external THEN f.externalurl END, 'filePath', CASE WHEN NOT f.external THEN f.filepath END, 'lastUpdate', f.uploadtime, 'fileId', cf.fileid, 'remove', cf.remove, 'replaceVariables', COALESCE(f.replacevariables, false), 'url', CASE WHEN f.external THEN f.externalurl ELSE ? || '/files/' || CASE WHEN COALESCE(c.filesdir, '') <> '' THEN c.filesdir || '/' ELSE '' END || f.filepath END) FROM configurationfiles cf LEFT JOIN uploadedfiles f ON f.id = cf.fileid AND f.customerid = ? LEFT JOIN customers c ON c.id = f.customerid WHERE cf.configurationid = ? ORDER BY cf.id`, []any{baseURL, user.CustomerID, id}},
	} {
		rows, err := database.Raw(relation.query, relation.args...).Rows()
		if err != nil {
			return configuration, err
		}
		values := make([]json.RawMessage, 0)
		for rows.Next() {
			var value json.RawMessage
			if err := rows.Scan(&value); err != nil {
				rows.Close()
				return configuration, err
			}
			values = append(values, value)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return configuration, err
		}
		*relation.dest = values
	}
	return configuration, nil
}

func LegacyConfigurationDetails(baseURL string) func(*gin.Context, *gorm.DB, legacyConsoleAccount) {
	return func(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
		id, ok := parseLegacyRouteID(c, "id")
		if !ok {
			return
		}
		result, err := legacyReadConfiguration(database, user, id, baseURL)
		if err != nil {
			writeLegacyAction(c, err, "legacy-configuration-detail")
			return
		}
		legacyPublicData(c, result)
	}
}

func lockLegacyConfiguration(database *gorm.DB, user legacyConsoleAccount, id int) error {
	var row legacyConfigurationSearchRow
	err := legacyConfigurationSearchQuery(database, user, "").Select("cfg.id").Where("cfg.id = ?", id).
		Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "cfg"}}).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errLegacyConsoleScope
	}
	return err
}

func LegacyDeleteConfiguration(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	id, ok := parseLegacyRouteID(c, "id")
	if !ok {
		return
	}
	err := database.Transaction(func(tx *gorm.DB) error {
		if err := lockLegacyConfiguration(tx, user, id); err != nil {
			return err
		}
		var used bool
		if err := tx.Raw("SELECT EXISTS (SELECT 1 FROM devices WHERE configurationid = ?)", id).Row().Scan(&used); err != nil {
			return err
		}
		if used {
			return legacyRejection("error.configuration.device.use")
		}
		if err := tx.Exec("DELETE FROM configurations WHERE id = ?", id).Error; err != nil {
			return err
		}
		return auditLegacyConsoleMutation(c, tx, user, "remove.configuration", gin.H{"id": id})
	})
	writeLegacyAction(c, err, "legacy-configuration-delete")
}

func LegacyUpgradeConfiguration(baseURL string) func(*gin.Context, *gorm.DB, legacyConsoleAccount) {
	return func(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
		var request struct {
			ConfigurationID int
			ApplicationID   int
		}
		if !decodeLegacyJSON(c, &request) {
			return
		}
		var result legacyConfigurationSearchRow
		err := database.Transaction(func(tx *gorm.DB) error {
			if err := lockLegacyConfiguration(tx, user, request.ConfigurationID); err != nil {
				return err
			}
			if err := requireLegacyConfigApp(tx, user.CustomerID, request.ApplicationID); err != nil {
				return err
			}
			if err := tx.Exec("SELECT mdm_config_app_upgrade(?::bigint, ?::bigint)", request.ConfigurationID, request.ApplicationID).Error; err != nil {
				return err
			}
			if err := queueAndroidStatusForConfigurations(tx, []int{request.ConfigurationID}); err != nil {
				return err
			}
			var err error
			result, err = legacyReadConfiguration(tx, user, request.ConfigurationID, baseURL)
			return err
		})
		if err != nil {
			writeLegacyAction(c, err, "legacy-configuration-upgrade")
			return
		}
		legacyPublicData(c, result)
	}
}

func requireLegacyConfigApp(tx *gorm.DB, customerID, appID int) error {
	var allowed bool
	err := tx.Raw("SELECT EXISTS (SELECT 1 FROM applications a JOIN customers owner ON owner.id = a.customerid WHERE a.id = ? AND (a.customerid = ? OR owner.master))",
		appID, customerID).Row().Scan(&allowed)
	if err == nil && !allowed {
		return errLegacyConsoleScope
	}
	return err
}

func checkLegacyConfigurationName(tx *gorm.DB, customerID, id int, name string) error {
	var duplicate bool
	err := tx.Raw("SELECT EXISTS (SELECT 1 FROM configurations WHERE customerid = ? AND id <> ? AND name = ?)", customerID, id, name).Row().Scan(&duplicate)
	if err == nil && duplicate {
		return legacyRejection("error.duplicate.configuration")
	}
	return err
}

func grantLegacyConfigurationAccess(tx *gorm.DB, user legacyConsoleAccount, id int) error {
	return tx.Exec("INSERT INTO userconfigurationaccess (userid, configurationid) SELECT id, ? FROM users WHERE id = ? AND NOT allconfigavailable", id, user.ID).Error
}

func LegacyCopyConfiguration(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	var request legacyConfigurationSearchRow
	if !decodeLegacyJSON(c, &request) {
		return
	}
	if strings.TrimSpace(request.Name) == "" {
		c.Status(http.StatusBadRequest)
		return
	}
	err := database.Transaction(func(tx *gorm.DB) error {
		if err := lockLegacyCustomer(tx, user.CustomerID); err != nil {
			return err
		}
		if err := lockLegacyConfiguration(tx, user, request.ID); err != nil {
			return err
		}
		if err := checkLegacyConfigurationName(tx, user.CustomerID, 0, request.Name); err != nil {
			return err
		}
		var source legacyConfigurationSearchRow
		if err := tx.Table("configurations").Where("id = ?", request.ID).Take(&source).Error; err != nil {
			return err
		}
		source.Name, source.Description = request.Name, request.Description
		values := legacyConfigurationColumns(source)
		values["customerid"], values["type"] = user.CustomerID, source.Type
		values["qrcodekey"] = strings.ReplaceAll(uuid.NewString(), "-", "")
		id, err := insertLegacyRow(tx, "configurations", values)
		if err != nil {
			return err
		}
		for _, relation := range []struct{ table, key, columns string }{
			{"configurationapplications", "configurationid", "applicationid, applicationversionid, remove, showicon, action, screenorder, keycode, bottom, longtap"},
			{"configurationapplicationsettings", "extrefid", "applicationid, name, type, value, comment, readonly, lastupdate, variable"},
			{"configurationapplicationparameters", "configurationid", "applicationid, skipversioncheck"},
			{"configurationfiles", "configurationid", "fileid, lastupdate, devicepath, remove"},
		} {
			statement := "INSERT INTO " + relation.table + " (" + relation.key + ", " + relation.columns + ") SELECT ?, " + relation.columns + " FROM " + relation.table + " WHERE " + relation.key + " = ?"
			if err := tx.Exec(statement, id, source.ID).Error; err != nil {
				return err
			}
		}
		if err := grantLegacyConfigurationAccess(tx, user, id); err != nil {
			return err
		}
		return auditLegacyConsoleMutation(c, tx, user, "copy.configuration", gin.H{"id": id, "sourceId": source.ID, "name": source.Name})
	})
	writeLegacyAction(c, err, "legacy-configuration-copy")
}

func (commands LegacyAndroidCommands) SaveConfiguration(jwtSecret, baseURL string) func(*gin.Context, *gorm.DB, legacyConsoleAccount) {
	return func(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
		pushOptions, defaultFilePath, disableLocation := "mqttWorker", "/", false
		request := legacyConfigurationSearchRow{
			IconSize: "SMALL", DesktopHeader: "NO_HEADER", RequestUpdates: "DONOTTRACK", AppPermissions: "GRANTALL", DownloadUpdates: "UNLIMITED",
			PushOptions: &pushOptions, DefaultFilePath: &defaultFilePath, DisableLocation: &disableLocation, UseDefaultDesignSettings: true,
		}
		if !decodeLegacyJSON(c, &request) {
			return
		}
		if request.ID < 0 || strings.TrimSpace(request.Name) == "" {
			c.Status(http.StatusBadRequest)
			return
		}
		newConfig := request.ID == 0
		if newConfig {
			_, creator, ok := authenticateLegacyConsole(c, jwtSecret, "add_config")
			if !ok {
				return
			}
			if !creator.Allowed {
				androidSyncResponse(c, "error.permission.denied")
				return
			}
		}
		var result legacyConfigurationSearchRow
		err := commands.mutate(database, legacyCommand{MessageType: "configUpdated"}, func(tx *gorm.DB) ([]legacyCommandDevice, error) {
			if err := lockLegacyCustomer(tx, user.CustomerID); err != nil {
				return nil, err
			}
			if err := checkLegacyConfigurationName(tx, user.CustomerID, request.ID, request.Name); err != nil {
				return nil, err
			}
			for _, field := range []*int{request.MainAppID, request.ContentAppID} {
				if field == nil || *field == 0 {
					continue
				}
				var appID int
				if err := tx.Raw("SELECT applicationid FROM applicationversions WHERE id = ?", *field).Row().Scan(&appID); err != nil {
					return nil, errLegacyConsoleScope
				}
				if err := requireLegacyConfigApp(tx, user.CustomerID, appID); err != nil {
					return nil, err
				}
			}
			values := legacyConfigurationColumns(request)
			if newConfig {
				values["customerid"], values["type"], values["disablelocation"] = user.CustomerID, request.Type, false
				values["qrcodekey"] = strings.ReplaceAll(uuid.NewString(), "-", "")
				id, err := insertLegacyRow(tx, "configurations", values)
				if err != nil {
					return nil, err
				}
				request.ID = id
				if err := grantLegacyConfigurationAccess(tx, user, id); err != nil {
					return nil, err
				}
			} else {
				if err := lockLegacyConfiguration(tx, user, request.ID); err != nil {
					return nil, err
				}
				if err := tx.Table("configurations").Where("id = ?", request.ID).Updates(values).Error; err != nil {
					return nil, err
				}
			}
			if err := replaceLegacyConfigurationData(tx, user, request); err != nil {
				return nil, err
			}
			if err := auditLegacyConsoleMutation(c, tx, user, "update.configuration", gin.H{"id": request.ID, "name": request.Name}); err != nil {
				return nil, err
			}
			if !newConfig {
				if err := refreshLegacyKioskApps(tx, []int{request.ID}, false); err != nil {
					return nil, err
				}
				if err := queueAndroidStatusForConfigurations(tx, []int{request.ID}); err != nil {
					return nil, err
				}
			}
			var err error
			result, err = legacyReadConfiguration(tx, user, request.ID, baseURL)
			if err != nil || newConfig {
				return nil, err
			}
			return legacyCommandTargets(tx.Table("devices d").Where("d.customerid = ? AND d.configurationid = ?", user.CustomerID, request.ID))
		})
		if err != nil {
			writeLegacyAction(c, err, "legacy-configuration-save")
			return
		}
		legacyPublicData(c, result)
	}
}

func replaceLegacyConfigurationData(tx *gorm.DB, user legacyConsoleAccount, request legacyConfigurationSearchRow) error {
	id := request.ID
	for _, relation := range []struct{ table, key string }{{"configurationapplications", "configurationid"}, {"configurationapplicationsettings", "extrefid"}, {"configurationfiles", "configurationid"}} {
		if err := tx.Exec("DELETE FROM "+relation.table+" WHERE "+relation.key+" = ?", id).Error; err != nil {
			return err
		}
	}
	for _, data := range request.Applications {
		var app legacyConsoleApplication
		if err := json.Unmarshal(data, &app); err != nil {
			return err
		}
		if app.Action < 0 || app.Action > 2 {
			return legacyRejection("error.internal.server")
		}
		version := app.UsedVersionID
		if version == nil {
			version = app.LatestVersion
		}
		result := tx.Exec(`INSERT INTO configurationapplications(configurationid, applicationid, applicationversionid, remove, showicon, action, screenorder, keycode, bottom, longtap) SELECT ?, a.id, v.id, ?, ?, ?, ?, ?, ?, ? FROM applications a JOIN customers owner ON owner.id = a.customerid JOIN applicationversions v ON v.applicationid = a.id AND v.id = COALESCE(?, a.latestversion) WHERE a.id = ? AND (a.customerid = ? OR owner.master)`,
			id, app.Action == 2, app.ShowIcon, app.Action, app.ScreenOrder, app.KeyCode, app.Bottom, app.LongTap,
			version, app.ID, user.CustomerID)
		if err := legacyRequireWrite(result); err != nil {
			return err
		}
	}
	for _, data := range request.ApplicationSettings {
		var setting legacyConsoleAppSetting
		if err := json.Unmarshal(data, &setting); err != nil {
			return err
		}
		if err := requireLegacyConfigApp(tx, user.CustomerID, setting.ApplicationID); err != nil {
			return err
		}
		if err := tx.Exec("INSERT INTO configurationapplicationsettings (extrefid, applicationid, name, type, value, comment, readonly, lastupdate, variable) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
			id, setting.ApplicationID, setting.Name, setting.Type, setting.Value, setting.Comment, setting.Readonly, setting.LastUpdate, setting.Variable).Error; err != nil {
			return err
		}
	}
	for _, data := range request.ApplicationUsageParameters {
		var param legacyConfigurationUsage
		if err := json.Unmarshal(data, &param); err != nil {
			return err
		}
		if err := requireLegacyConfigApp(tx, user.CustomerID, param.ApplicationID); err != nil {
			return err
		}
		if err := legacyConsoleUpsert(tx, "configurationapplicationparameters", map[string]any{
			"configurationid": id, "applicationid": param.ApplicationID, "skipversioncheck": param.SkipVersionCheck,
		}, "configurationid", "applicationid"); err != nil {
			return err
		}
	}
	for _, data := range request.Files {
		var file legacyConfigurationFileLink
		if err := json.Unmarshal(data, &file); err != nil {
			return err
		}
		if !file.OverrideDevicePath && file.FileID != nil {
			file.DevicePath = nil
		}
		if file.FileID == nil {
			if !file.Remove || file.DevicePath == nil || *file.DevicePath == "" {
				return errLegacyConsoleScope
			}
			if err := tx.Exec("INSERT INTO configurationfiles (configurationid, lastupdate, devicepath, remove) VALUES (?, 0, ?, true)", id, file.DevicePath).Error; err != nil {
				return err
			}
		} else {
			result := tx.Exec("INSERT INTO configurationfiles (configurationid, fileid, lastupdate, devicepath, remove) SELECT ?, id, 0, ?, ? FROM uploadedfiles WHERE id = ? AND customerid = ?",
				id, file.DevicePath, file.Remove, *file.FileID, user.CustomerID)
			if err := legacyRequireWrite(result); err != nil {
				return err
			}
		}
	}
	return nil
}

func legacyRequireWrite(result *gorm.DB) error {
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errLegacyConsoleScope
	}
	return nil
}

func legacyConfigurationColumns(config legacyConfigurationSearchRow) map[string]any {
	return map[string]any{
		"name":                     config.Name,
		"description":              config.Description,
		"password":                 config.Password,
		"backgroundcolor":          config.BackgroundColor,
		"textcolor":                config.TextColor,
		"backgroundimageurl":       config.BackgroundImageURL,
		"iconsize":                 config.IconSize,
		"desktopheader":            config.DesktopHeader,
		"desktopheadertemplate":    config.DesktopHeaderTemplate,
		"displaystatus":            config.DisplayStatus,
		"requestupdates":           config.RequestUpdates,
		"disablelocation":          config.DisableLocation,
		"apppermissions":           config.AppPermissions,
		"pushoptions":              config.PushOptions,
		"keepalivetime":            config.KeepaliveTime,
		"autobrightness":           config.AutoBrightness,
		"brightness":               config.Brightness,
		"managetimeout":            config.ManageTimeout,
		"timeout":                  config.Timeout,
		"lockvolume":               config.LockVolume,
		"managevolume":             config.ManageVolume,
		"volume":                   config.Volume,
		"passwordmode":             config.PasswordMode,
		"orientation":              config.Orientation,
		"rundefaultlauncher":       config.RunDefaultLauncher,
		"disablescreenshots":       config.DisableScreenshots,
		"autostartforeground":      config.AutostartForeground,
		"usedefaultdesignsettings": config.UseDefaultDesignSettings,
		"timezone":                 config.TimeZone,
		"allowedclasses":           config.AllowedClasses,
		"newserverurl":             config.NewServerURL,
		"locksafesettings":         config.LockSafeSettings,
		"permissive":               config.Permissive,
		"kioskexit":                config.KioskExit,
		"showwifi":                 config.ShowWifi,
		"gps":                      config.GPS,
		"bluetooth":                config.Bluetooth,
		"wifi":                     config.Wifi,
		"mobiledata":               config.MobileData,
		"usbstorage":               config.USBStorage,
		"mainappid":                config.MainAppID,
		"contentappid":             config.ContentAppID,
		"eventreceivingcomponent":  config.EventReceivingComponent,
		"kioskmode":                config.KioskMode,
		"wifissid":                 config.WifiSSID,
		"wifipassword":             config.WifiPassword,
		"wifisecuritytype":         config.WifiSecurityType,
		"encryptdevice":            config.EncryptDevice,
		"qrparameters":             config.QRParameters,
		"adminextras":              config.AdminExtras,
		"mobileenrollment":         config.MobileEnrollment,
		"kioskhome":                config.KioskHome,
		"kioskrecents":             config.KioskRecents,
		"kiosknotifications":       config.KioskNotifications,
		"kiosksysteminfo":          config.KioskSystemInfo,
		"kioskkeyguard":            config.KioskKeyguard,
		"kiosklockbuttons":         config.KioskLockButtons,
		"kioskscreenon":            config.KioskScreenOn,
		"launcherurl":              config.LauncherURL,
		"restrictions":             config.Restrictions,
		"autoupdate":               config.AutoUpdate,
		"blockstatusbar":           config.BlockStatusBar,
		"systemupdatetype":         config.SystemUpdateType,
		"systemupdatefrom":         config.SystemUpdateFrom,
		"systemupdateto":           config.SystemUpdateTo,
		"scheduleappupdate":        config.ScheduleAppUpdate,
		"appupdatefrom":            config.AppUpdateFrom,
		"appupdateto":              config.AppUpdateTo,
		"downloadupdates":          config.DownloadUpdates,
		"defaultfilepath":          config.DefaultFilePath,
	}
}
