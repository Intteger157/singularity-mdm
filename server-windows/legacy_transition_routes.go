package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/handlers"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/middleware"
	appstorage "github.com/Intteger157/singularity-mdm/server-windows/internal/storage"
)

func registerLegacyTransitionRoutes(legacy *gin.RouterGroup, publicIP gin.HandlerFunc, clientIP middleware.LegacyClientIP, jwtSecret string) {
	consoleIP := clientIP.Allowlist(os.Getenv("GO_LEGACY_CONSOLE_ALLOWED_IPS"))
	private := legacy.Group("", handlers.LegacyPublicCORS, consoleIP, handlers.LegacyAuditIP(clientIP.Resolve))
	public := legacy.Group("", handlers.LegacyPublicCORS, publicIP)
	baseURL := strings.TrimRight(os.Getenv("GO_ANDROID_BASE_URL"), "/")
	writeDir := legacyDirectory("GO_LEGACY_FILE_WRITE_DIR", appstorage.FilesDirectory())
	files := handlers.LegacyFileWrites{
		LegacyConsoleFiles: handlers.LegacyConsoleFiles{Directory: writeDir, BaseURL: baseURL},
		TempDir:            legacyDirectory("GO_LEGACY_UPLOAD_TEMP_DIR", filepath.Join(os.TempDir(), "hmdm-go-uploads")),
	}
	provisioning := handlers.LegacyProvisioning{
		BaseURL:     baseURL,
		ContextPath: os.Getenv("GO_ANDROID_LEGACY_CONTEXT_PATH"),
		Directory:   legacyDirectory("GO_ANDROID_FILES_DIR", appstorage.FilesDirectory()),
	}
	videos := handlers.LegacyVideos{BaseURL: baseURL, Directory: legacyDirectory("GO_LEGACY_VIDEO_DIR", filepath.Join(writeDir, "videos"))}
	commands := handlers.NewLegacyAndroidCommands()

	orgAdminRoleID := legacyOrgAdminRoleID()
	fastSearchChars := legacyFastSearchChars()
	console := handlers.LegacyConsoleLookup(jwtSecret, "")
	accounts := handlers.LegacyUserManagementHandler(jwtSecret, orgAdminRoleID)
	roles := handlers.LegacyRoleManagementHandler(jwtSecret, orgAdminRoleID)
	editDevices := handlers.LegacyConsoleLookup(jwtSecret, "edit_devices")
	configs := handlers.LegacyConsoleLookup(jwtSecret, "configurations")
	copyConfig := handlers.LegacyConsoleLookup(jwtSecret, "copy_config")
	viewFiles := handlers.LegacyConsoleLookup(jwtSecret, "files")
	editFiles := handlers.LegacyConsoleLookup(jwtSecret, "edit_files")
	editApps := handlers.LegacyConsoleLookup(jwtSecret, "edit_applications")
	editVersions := handlers.LegacyConsoleLookup(jwtSecret, "edit_application_versions")
	pushAPI := handlers.LegacyConsoleLookup(jwtSecret, "push_api")
	push := handlers.LegacyConsolePlugin(jwtSecret, "push", "plugin_push_send")
	messaging := handlers.LegacyConsolePlugin(jwtSecret, "messaging", "plugin_messaging_send")
	info := handlers.LegacyConsolePlugin(jwtSecret, "deviceinfo", "")
	logs := handlers.LegacyConsolePlugin(jwtSecret, "devicelog", "plugin_devicelog_access")
	inventory := handlers.LegacyConsolePlugin(jwtSecret, "deviceinventory", "plugin_deviceinventory_access")
	reset := handlers.LegacyConsolePlugin(jwtSecret, "devicereset", "plugin_devicereset_access")
	remote := handlers.LegacyConsolePlugin(jwtSecret, "deviceremote", "plugin_deviceremote_access")

	private.PUT("/rest/plugins/devicereset/private/lock", reset(commands.Reset("lock")))
	private.PUT("/rest/plugins/devicereset/private/unlock", reset(commands.Reset("unlock")))
	private.PUT("/rest/plugins/devicereset/private/reboot", reset(commands.Reset("reboot")))
	private.PUT("/rest/plugins/devicereset/private/reset", reset(commands.Reset("reset")))
	private.PUT("/rest/plugins/devicereset/private/password", reset(commands.Reset("password")))
	private.PUT("/rest/plugins/deviceremote/private/start", remote(commands.Remote(true)))
	private.PUT("/rest/plugins/deviceremote/private/stop", remote(commands.Remote(false)))
	private.GET("/rest/plugins/deviceinventory/private/scan/:deviceNumber", inventory(commands.InventoryScan))
	private.POST("/rest/plugins/deviceinventory/private/scan", inventory(commands.InventoryScan))
	private.PUT("/rest/plugins/deviceinfo/deviceinfo-plugin-settings/private", info(commands.SaveDeviceInfoSettings))
	private.POST("/rest/private/devices/:id/applicationSettings/notify", console(commands.NotifyApplicationSettings))
	private.PUT("/rest/private/users", accounts(handlers.LegacySaveUser))
	private.PUT("/rest/private/users/details", console(handlers.LegacySaveUserDetails))
	private.DELETE("/rest/private/users/other/:id", accounts(handlers.LegacyDeleteUser))
	private.PUT("/rest/private/users/superadmin/password", console(handlers.LegacySuperAdminPassword))
	private.PUT("/rest/private/roles", roles(handlers.LegacySaveRole(orgAdminRoleID)))
	private.DELETE("/rest/private/roles/:id", roles(handlers.LegacyDeleteRole(orgAdminRoleID)))
	public.GET("/rest/public/qr/:id", provisioning.QR(true))
	public.GET("/rest/public/qr/json/:id", provisioning.QR(false))
	public.PUT("/rest/public/stats", handlers.LegacySaveUsageStats)
	private.PUT("/rest/private/devices", editDevices(commands.SaveDevice(fastSearchChars)))
	private.DELETE("/rest/private/devices/:id", editDevices(handlers.LegacyRemoveDevices))
	private.POST("/rest/private/devices/deleteBulk", editDevices(handlers.LegacyRemoveDevices))
	private.POST("/rest/private/devices/groupBulk", editDevices(handlers.LegacyDeviceGroupBulk))
	private.GET("/rest/private/devices/number/:number", console(handlers.LegacyDeviceByNumber))
	private.POST("/rest/private/devices/search", console(handlers.LegacySearchDevices(baseURL)))
	private.GET("/rest/private/configurations/:id", configs(handlers.LegacyConfigurationDetails(baseURL)))
	private.DELETE("/rest/private/configurations/:id", copyConfig(handlers.LegacyDeleteConfiguration))
	private.PUT("/rest/private/configurations", configs(commands.SaveConfiguration(jwtSecret, baseURL)))
	private.PUT("/rest/private/configurations/copy", copyConfig(handlers.LegacyCopyConfiguration))
	private.PUT("/rest/private/configurations/application/upgrade", configs(handlers.LegacyUpgradeConfiguration(baseURL)))
	private.GET("/rest/plugins/devicelog/log/private/devices/:id/collection", logs(handlers.LegacyLauncherLogCollection))
	private.PUT("/rest/plugins/devicelog/log/private/devices/:id/collection", logs(commands.SetLauncherLogCollection))
	private.PUT("/rest/plugins/devicelog/devicelog-plugin-settings/private/rule", logs(commands.SaveLogRule))
	private.DELETE("/rest/plugins/devicelog/devicelog-plugin-settings/private/rule/:id", logs(commands.DeleteLogRule))
	private.POST("/rest/private/push", pushAPI(commands.Send("api")))
	private.POST("/rest/plugins/push/private/send", push(commands.Send("push")))
	private.POST("/rest/plugins/messaging/private/send", messaging(commands.Send("messaging")))
	private.POST("/rest/private/web-ui-files/raw", editFiles(files.UploadRaw))
	private.GET("/rest/private/web-ui-files/:filePath", viewFiles(files.Download))
	private.POST("/rest/private/web-ui-files/update", editFiles(files.Update))
	private.POST("/rest/private/web-ui-files/remove", editFiles(files.Remove))
	private.POST("/rest/private/web-ui-files/configurations", editFiles(commands.SaveFileConfigurations))
	private.POST("/rest/private/config-files", console(files.DirectUpload(false)))
	private.POST("/rest/private/icon-files", console(files.DirectUpload(true)))
	private.PUT("/rest/private/applications/web", editApps(handlers.LegacySaveWebApplication))
	private.POST("/rest/private/applications/configurations", editApps(commands.SaveApplicationLinks(false)))
	private.POST("/rest/private/applications/version/configurations", editVersions(commands.SaveApplicationLinks(true)))
	private.DELETE("/rest/private/applications/:id", editApps(files.DeleteApplication(false)))
	private.DELETE("/rest/private/applications/versions/:id", editVersions(files.DeleteApplication(true)))
	private.POST("/rest/videos", console(videos.Upload))
	public.GET("/rest/videos/:fileName", videos.Download)
}

func legacyDirectory(name, fallback string) string {
	if directory := os.Getenv(name); directory != "" {
		return directory
	}
	return fallback
}

func legacyFastSearchChars() int {
	if parsed, err := strconv.Atoi(os.Getenv("GO_LEGACY_DEVICE_FAST_SEARCH_CHARS")); err == nil && parsed > 0 {
		return parsed
	}
	return 5
}
