package main

import (
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/handlers"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/middleware"
	appstorage "github.com/Intteger157/singularity-mdm/server-windows/internal/storage"
)

func registerLegacyConsoleAdminRoutes(legacy *gin.RouterGroup, publicIP gin.HandlerFunc, clientIP middleware.LegacyClientIP, jwtSecret, hashSecret string) {
	consoleIP := clientIP.Allowlist(os.Getenv("GO_LEGACY_CONSOLE_ALLOWED_IPS"))
	private := legacy.Group("", handlers.LegacyPublicCORS, consoleIP, handlers.LegacyAuditIP(clientIP.Resolve))
	admin := private.Group("/rest/private")
	public := legacy.Group("", handlers.LegacyPublicCORS, publicIP)

	directory := os.Getenv("GO_ANDROID_FILES_DIR")
	if directory == "" {
		directory = appstorage.FilesDirectory()
	}
	files := handlers.LegacyConsoleFiles{Directory: directory, BaseURL: strings.TrimRight(os.Getenv("GO_ANDROID_BASE_URL"), "/")}
	console := handlers.LegacyConsoleLookup(jwtSecret, "")
	settings := handlers.LegacyConsoleLookup(jwtSecret, "settings")
	filesAccess := handlers.LegacyConsoleLookup(jwtSecret, "files")

	admin.GET("/customers/search", console(handlers.LegacyCustomerSearch))
	admin.GET("/customers/search/:value", console(handlers.LegacyCustomerSearch))
	admin.POST("/customers/search", console(handlers.LegacyCustomerSearch))
	admin.GET("/customers/:id/edit", console(handlers.LegacyCustomerDetails))
	admin.GET("/users/:id", handlers.LegacyConsoleUserDetails(jwtSecret))
	admin.GET("/users/all", settings(handlers.LegacyConsoleUsers))
	admin.GET("/users/superadmin/all/:customerId", console(handlers.LegacyConsoleUsers))
	admin.GET("/settings", console(handlers.LegacyConsoleSettings))
	admin.POST("/settings/design", settings(handlers.LegacySaveDesignSettings))
	admin.POST("/settings/lang", settings(handlers.LegacySaveLanguageSettings))
	admin.POST("/settings/misc", settings(handlers.LegacySaveMiscSettings))
	admin.POST("/settings/android-enrollment", settings(handlers.LegacySaveAndroidEnrollmentDefaults))
	admin.POST("/settings/security", settings(handlers.LegacySaveConsoleSecurity))
	admin.POST("/settings/userRoles/common", settings(handlers.LegacySaveRoleSettings))
	admin.PUT("/groups", settings(handlers.LegacySaveGroup))
	admin.DELETE("/groups/:id", settings(handlers.LegacyRemoveGroup))
	admin.PUT("/icons", console(handlers.LegacySaveIcon))
	admin.DELETE("/icons/:id", settings(handlers.LegacyRemoveIcon))
	admin.PUT("/applications/validatePkg", console(handlers.LegacyValidateApplication))
	admin.GET("/web-ui-files/search", filesAccess(files.Search))
	admin.GET("/web-ui-files/search/:value", filesAccess(files.Search))
	admin.GET("/web-ui-files/apps/:url", filesAccess(handlers.LegacyFileApplications))
	admin.GET("/web-ui-files/configurations/:id", filesAccess(handlers.LegacyFileConfigurations))
	admin.GET("/web-ui-files/limit", console(files.Limit))
	admin.GET("/devices/:id/applicationSettings", console(handlers.LegacyDeviceApplicationSettings))
	admin.POST("/devices/:id/applicationSettings", console(handlers.LegacySaveDeviceApplicationSettings))
	admin.POST("/devices/:id/description", handlers.LegacyConsoleLookup(jwtSecret, "edit_device_desc")(handlers.LegacySaveDeviceDescription))

	messagingDelete := handlers.LegacyAndroidConsolePlugin(jwtSecret, "messaging", "plugin_messaging_delete")
	push := handlers.LegacyAndroidConsolePlugin(jwtSecret, "push", "")
	pushDelete := handlers.LegacyAndroidConsolePlugin(jwtSecret, "push", "plugin_push_delete")
	inventory := handlers.LegacyConsolePlugin(jwtSecret, "deviceinventory", "plugin_deviceinventory_access")
	logSettings := handlers.LegacyAndroidConsolePlugin(jwtSecret, "devicelog", "plugin_devicelog_access")
	deviceLog := handlers.LegacyConsolePlugin(jwtSecret, "devicelog", "plugin_devicelog_access")
	deviceLogExport := handlers.LegacyConsolePluginExport(jwtSecret, "devicelog", "plugin_devicelog_access")
	info := handlers.LegacyConsolePlugin(jwtSecret, "deviceinfo", "plugin_deviceinfo_access")
	infoExport := handlers.LegacyConsolePluginExport(jwtSecret, "deviceinfo", "plugin_deviceinfo_access")

	private.GET("/rest/plugin/main/private/active", console(handlers.LegacyConsolePlugins(false)))
	private.GET("/rest/plugin/main/private/available", console(handlers.LegacyConsolePlugins(true)))
	private.POST("/rest/plugin/main/private/disabled", handlers.LegacyConsoleLookup(jwtSecret, "plugins_customer_access_management")(handlers.LegacyDisableConsolePlugins))
	public.GET("/rest/plugin/main/public/registered", handlers.LegacyRegisteredPlugins)
	private.POST("/rest/plugins/audit/private/log/search", handlers.LegacyAndroidConsolePlugin(jwtSecret, "audit", "plugin_audit_access")(handlers.LegacyAuditSearch))
	private.DELETE("/rest/plugins/messaging/:id", messagingDelete(handlers.LegacyDeletePluginHistory("plugin_messaging_messages", false)))
	private.GET("/rest/plugins/messaging/private/purge/:days", messagingDelete(handlers.LegacyDeletePluginHistory("plugin_messaging_messages", true)))
	private.POST("/rest/plugins/messaging/private/search", handlers.LegacyAndroidConsolePlugin(jwtSecret, "messaging", "")(handlers.LegacySearchMessages(false)))
	private.DELETE("/rest/plugins/push/private/:id", pushDelete(handlers.LegacyDeletePluginHistory("plugin_push_messages", false)))
	private.GET("/rest/plugins/push/private/purge/:days", pushDelete(handlers.LegacyDeletePluginHistory("plugin_push_messages", true)))
	private.POST("/rest/plugins/push/private/search", push(handlers.LegacySearchMessages(true)))
	private.POST("/rest/plugins/push/private/searchTasks", push(handlers.LegacySearchPushTasks))
	private.PUT("/rest/plugins/push/private/task", handlers.LegacyConsolePlugin(jwtSecret, "push", "plugin_push_delete")(handlers.LegacySavePushTask))
	private.DELETE("/rest/plugins/push/private/task/:id", pushDelete(handlers.LegacyDeletePluginHistory("plugin_push_schedule", false)))
	private.GET("/rest/plugins/deviceinventory/private/:deviceNumber", inventory(handlers.LegacyDeviceInventory))
	public.POST("/rest/plugins/deviceinventory/public/upload", handlers.LegacyUploadDeviceInventory(hashSecret))
	private.GET("/rest/plugins/devicelocation/private/:deviceNumber", handlers.LegacyConsolePlugin(jwtSecret, "devicelocation", "plugin_devicelocation_access")(handlers.LegacyDeviceLocation))
	private.GET("/rest/plugins/devicelog/devicelog-plugin-settings/private", logSettings(handlers.LegacyDeviceLogSettings))
	private.PUT("/rest/plugins/devicelog/devicelog-plugin-settings/private", logSettings(handlers.LegacySaveDeviceLogSettings))
	private.POST("/rest/plugins/devicelog/log/private/search", deviceLog(handlers.LegacyDeviceLogSearch(false)))
	private.POST("/rest/plugins/devicelog/log/private/search/export", deviceLogExport(handlers.LegacyDeviceLogSearch(true)))
	private.GET("/rest/plugins/deviceinfo/deviceinfo/private/:deviceNumber", info(handlers.LegacyDeviceInfoDetails))
	private.GET("/rest/plugins/deviceinfo/deviceinfo/private/search/device", info(handlers.LegacyDeviceInfoLookup))
	private.POST("/rest/plugins/deviceinfo/deviceinfo/private/search/dynamic", info(handlers.LegacyDeviceInfoHistory(false)))
	private.POST("/rest/plugins/deviceinfo/deviceinfo/private/export", infoExport(handlers.LegacyDeviceInfoHistory(true)))
}
