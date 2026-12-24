package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Intteger157/singularity-mdm/server-windows/internal/androidpush"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/handlers"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/legacyfiles"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/legacymarketing"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/middleware"
	appstorage "github.com/Intteger157/singularity-mdm/server-windows/internal/storage"
	"github.com/gin-gonic/gin"
)

const defaultListenAddr = ":8082"

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if len(os.Args) > 1 {
		if err := runDatabaseCommand(os.Args[1:], dsn); err != nil {
			log.Fatal(err)
		}
		return
	}
	if dsn == "" {
		log.Fatal("DATABASE_URL is required")
	}

	standalone := os.Getenv("GO_MDM_STANDALONE") == "true"
	mailchimp, err := configureMailchimp()
	if err != nil {
		log.Fatal(err)
	}
	filesDirectory := legacyDirectory("GO_ANDROID_FILES_DIR", appstorage.FilesDirectory())
	if standalone {
		if err := db.PrepareStandalone(context.Background(), dsn, filesDirectory, legacyFastSearchChars()); err != nil {
			log.Fatalf("standalone database preparation failed: %v", err)
		}
	}
	if _, err := db.InitDB(dsn); err != nil {
		log.Fatalf("database init failed: %v", err)
	}
	if standalone {
		if err := handlers.StartAndroidStatusRefresh(context.Background(), db.DB); err != nil {
			log.Fatalf("Android status refresh init failed: %v", err)
		}
		go legacyfiles.RunScanner(context.Background(), db.DB, filesDirectory)
		if javaBoolean(os.Getenv("GO_LEGACY_CUSTOMER_AUTO_STATUS_ENABLED")) {
			go db.RunCustomerStatusRefresh(context.Background(), db.DB, mailchimp)
		}
	}
	if os.Getenv("GO_ANDROID_BACKGROUND_ENABLED") == "true" {
		location := time.Local
		if name := os.Getenv("GO_ANDROID_SCHEDULE_TIME_ZONE"); name != "" {
			var err error
			location, err = time.LoadLocation(name)
			if err != nil {
				log.Fatalf("invalid GO_ANDROID_SCHEDULE_TIME_ZONE: %v", err)
			}
		}
		broker := androidpush.ConnectMQTT(os.Getenv("GO_ANDROID_MQTT_URL"), os.Getenv("GO_ANDROID_MQTT_USER"), os.Getenv("GO_ANDROID_MQTT_PASSWORD"))
		if err := androidpush.StartMaintenance(context.Background(), db.DB, broker, location); err != nil {
			log.Fatalf("Android background tasks init failed: %v", err)
		}
	}

	listenAddr := os.Getenv("LISTEN_ADDR")
	if listenAddr == "" {
		listenAddr = defaultListenAddr
	}

	router := gin.New()
	router.Use(gin.LoggerWithConfig(gin.LoggerConfig{SkipQueryString: true, Skip: func(c *gin.Context) bool {
		path := c.Request.URL.Path
		return strings.HasPrefix(path, "/rest/public/passwordReset/") || strings.HasPrefix(path, "/rest/public/signup/verifyToken/")
	}}), gin.Recovery())
	// Keep multipart parsing memory small so large uploads spill to disk instead of RAM.
	router.MaxMultipartMemory = 32 << 20

	if err := appstorage.EnsureAppsDirectory(); err != nil {
		log.Printf("apps storage directory init failed: %v", err)
	}
	appsDir := appstorage.AppsDirectory()
	if entries, err := os.ReadDir(appsDir); err != nil {
		log.Printf("apps storage directory %q unreadable: %v", appsDir, err)
	} else {
		log.Printf("apps storage directory %q (%d file(s)) served at /storage/apps/", appsDir, len(entries))
	}
	router.StaticFS("/storage/apps", gin.Dir(appsDir, false))

	if err := appstorage.EnsureFilesDirectory(); err != nil {
		log.Printf("files storage directory init failed: %v", err)
	}
	filesDir := appstorage.FilesDirectory()
	if entries, err := os.ReadDir(filesDir); err != nil {
		log.Printf("files storage directory %q unreadable: %v", filesDir, err)
	} else {
		log.Printf("files storage directory %q (%d file(s)) served at /storage/files/", filesDir, len(entries))
	}

	if err := appstorage.EnsureAgentDirectory(); err != nil {
		log.Printf("agent storage directory init failed: %v", err)
	}
	agentBinaryPath := appstorage.AgentBinaryPath()
	if appstorage.AgentBinaryConfigured() {
		log.Printf("agent binary %q served at %s", agentBinaryPath, appstorage.AgentPublicPath())
	} else {
		log.Printf("autopilot agent binary missing at %q — publish files/singularity-autopilot/singularity-agent.exe for bootstrap enrollment", agentBinaryPath)
	}

	// Console operators authenticate with the JWT minted by the Java server, so
	// both servers must be configured with the same signing secret.
	registerRoutes(router, handlers.NewWindowsHandler(), os.Getenv("JWT_SECRET"), mailchimp)

	uploadTimeout := 60 * time.Minute
	srv := &http.Server{
		Addr:         listenAddr,
		Handler:      router,
		ReadTimeout:  uploadTimeout,
		WriteTimeout: uploadTimeout,
		IdleTimeout:  uploadTimeout,
	}

	log.Printf("server-windows listening on %s (upload timeouts=%s)", listenAddr, uploadTimeout)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func runDatabaseCommand(args []string, dsn string) error {
	if len(args) != 1 && len(args) != 2 {
		return fmt.Errorf("usage: server-windows [db-check | db-bootstrap | db-preflight ROOT.xml]")
	}
	switch args[0] {
	case "db-check", "db-bootstrap":
		if len(args) != 1 {
			return fmt.Errorf("%s takes no arguments", args[0])
		}
	case "db-preflight":
		if len(args) != 2 {
			return fmt.Errorf("db-preflight requires the deployed Tomcat ROOT.xml path")
		}
	default:
		return fmt.Errorf("usage: server-windows [db-check | db-bootstrap | db-preflight ROOT.xml]")
	}
	if dsn == "" {
		return fmt.Errorf("DATABASE_URL is required for %s", args[0])
	}
	ctx := context.Background()
	if args[0] == "db-preflight" {
		if err := checkLegacyTomcatAuth(args[1]); err != nil {
			return err
		}
		if _, err := configureMailchimp(); err != nil {
			return err
		}
		if err := db.CheckStandalone(ctx, dsn); err != nil {
			return err
		}
		log.Print("standalone schema and authentication checks passed")
		return nil
	}
	if args[0] == "db-check" {
		if err := db.CheckLegacySchema(ctx, dsn); err != nil {
			return err
		}
		log.Print("legacy schema check passed")
		return nil
	}
	if err := db.BootstrapLegacySchema(ctx, dsn, os.Getenv("HMDM_BOOTSTRAP_ADMIN_PASSWORD")); err != nil {
		return err
	}
	log.Print("private schema baseline is installed")
	return nil
}

// registerRoutes wires every HTTP route onto the router, split into the four
// trust zones: public, Windows agent protocol, shared agent/console, and
// console-only.
func registerRoutes(router *gin.Engine, windowsHandler *handlers.WindowsHandler, jwtSecret string, mailchimp *legacymarketing.Client) {
	var sessions *handlers.LegacySessions
	if os.Getenv("GO_LEGACY_FINAL_ENABLED") == "true" {
		var err error
		sessions, err = configureLegacySessions()
		if err != nil {
			log.Print("[legacy-sessions] invalid RSA key or session configuration")
		} else {
			router.Use(sessions.Authorize)
		}
	}
	// Legacy file lookups accept an encoded URL as one path segment.
	if os.Getenv("GO_LEGACY_CONSOLE_ADMIN_ENABLED") == "true" || os.Getenv("GO_LEGACY_TRANSITION_ENABLED") == "true" {
		router.UseRawPath = true
	}
	adminOnly := middleware.AdminAuth(jwtSecret)
	adminOrAgent := middleware.AdminOrAgent(jwtSecret)
	deviceAuth := middleware.RequireDeviceAuth()
	consoleOrDeviceAuth := middleware.RequireConsoleOrDeviceAuth()
	// Ordered after adminOnly everywhere it is used: it authorises the role that
	// AdminAuth resolves. The shared agent/console group is deliberately left
	// out — its routes are reads, and an agent request carries no role for
	// this to authorise.
	accessLevel := middleware.RequireAccessLevel()
	consoleAdmin := middleware.RequireConsoleAdministrator()

	legacyClientIP := middleware.NewLegacyClientIP(os.Getenv("GO_LEGACY_TRUSTED_PROXIES"), os.Getenv("GO_LEGACY_CLIENT_IP_HEADER"))
	publicIP := legacyClientIP.Allowlist(os.Getenv("GO_LEGACY_DEVICE_ALLOWED_IPS"))
	if os.Getenv("GO_CONSOLE_LOGIN_ENABLED") == "true" {
		consoleIP := legacyClientIP.Allowlist(os.Getenv("GO_LEGACY_CONSOLE_ALLOWED_IPS"))
		router.POST("/rest/public/jwt/login", publicIP, handlers.ConsolePasswordLogin(jwtSecret))
		router.GET("/rest/private/users/current", consoleIP, handlers.LegacyCurrentUser(jwtSecret))
		router.PUT("/rest/private/users/current", consoleIP, handlers.LegacyChangePassword(jwtSecret))
	}
	if os.Getenv("GO_ANDROID_SYNC_ENABLED") == "true" {
		router.POST("/rest/public/sync/info", publicIP, handlers.AndroidSyncInfo(legacyClientIP.Resolve))
		router.POST("/rest/public/sync/applicationSettings/:deviceId", publicIP, handlers.AndroidSyncApplicationSettings)
	}

	if os.Getenv("GO_ANDROID_CONFIGURATION_ENABLED") == "true" {
		configuration := handlers.AndroidSyncConfiguration(handlers.AndroidConfigurationOptions{
			BaseURL:                    os.Getenv("GO_ANDROID_BASE_URL"),
			HashSecret:                 os.Getenv("GO_ANDROID_HASH_SECRET"),
			SecureEnrollment:           javaBoolean(os.Getenv("GO_ANDROID_SECURE_ENROLLMENT")),
			PreventDuplicateEnrollment: javaBoolean(os.Getenv("GO_ANDROID_PREVENT_DUPLICATE_ENROLLMENT")),
			AppName:                    os.Getenv("GO_ANDROID_APP_NAME"),
			Vendor:                     os.Getenv("GO_ANDROID_VENDOR"),
		}, legacyClientIP.Resolve)
		router.GET("/rest/public/sync/configuration/:deviceId", publicIP, configuration)
		router.POST("/rest/public/sync/configuration/:deviceId", publicIP, configuration)
	}

	if os.Getenv("GO_ANDROID_NOTIFICATION_POLLING_ENABLED") == "true" {
		router.GET("/rest/notifications/device/:deviceNumber", handlers.AndroidNotifications)
	}
	registerLegacyAndroidRoutes(router, publicIP, legacyClientIP, jwtSecret, sessions, mailchimp)

	router.GET("/storage/files/*filepath", windowsHandler.ServeStoredFile)

	// Public bootstrap endpoints (no auth — OOBE machines have no session/JWT).
	router.GET("/api/windows/enroll", windowsHandler.GetEnrollBootstrapScript)
	router.GET("/rest/windows/enroll", windowsHandler.GetEnrollBootstrapScript)
	router.GET("/api/public/device-info/:deviceId", windowsHandler.GetPublicDeviceInfo)
	router.GET("/api/auth/sso-status", windowsHandler.GetPublicSSOStatus)
	router.GET("/rest/auth/sso-status", windowsHandler.GetPublicSSOStatus)
	router.GET("/api/auth/login/microsoft", windowsHandler.StartMicrosoftOAuth)
	router.GET("/rest/auth/login/microsoft", windowsHandler.StartMicrosoftOAuth)
	router.GET("/api/auth/callback/microsoft", windowsHandler.MicrosoftOAuthCallback)
	router.GET("/rest/auth/callback/microsoft", windowsHandler.MicrosoftOAuthCallback)
	router.GET("/api/windows/public/sso-status", windowsHandler.GetPublicSSOStatus)
	router.GET("/api/windows/public/auth/login/microsoft", windowsHandler.StartMicrosoftOAuth)
	router.GET("/api/windows/public/auth/callback/microsoft", windowsHandler.MicrosoftOAuthCallback)
	router.POST("/api/windows/register", windowsHandler.RegisterBootstrap)
	router.GET(appstorage.AgentPublicPath(), windowsHandler.DownloadAgentBinary)

	// Agent-side WebSocket relays. Agents present their enrollment token, which
	// each handler checks itself.
	router.GET("/api/terminal/client", deviceAuth, windowsHandler.HandleAgentTerminal)
	router.GET("/api/terminal/agent", deviceAuth, windowsHandler.HandleAgentTerminal)
	router.GET("/api/taskmgr/agent", deviceAuth, windowsHandler.HandleAgentTaskManager)
	router.GET("/api/filexplorer/agent", deviceAuth, windowsHandler.HandleAgentFileExplorer)

	remoteTickets := handlers.NewRemoteBrowserTickets()
	adminSockets := router.Group("/api")
	{
		adminSockets.GET("/terminal/operator", remoteTickets.Redeem("terminal"), adminOnly, accessLevel, windowsHandler.HandleAdminTerminal)
		adminSockets.GET("/terminal/admin", remoteTickets.Redeem("terminal"), adminOnly, accessLevel, windowsHandler.HandleAdminTerminal)
		adminSockets.GET("/taskmgr/admin", remoteTickets.Redeem("taskmgr"), adminOnly, accessLevel, windowsHandler.HandleAdminTaskManager)
		adminSockets.GET("/filexplorer/admin", remoteTickets.Redeem("filexplorer"), adminOnly, accessLevel, windowsHandler.HandleAdminFileExplorer)
	}

	rest := router.Group("/rest")
	rest.GET("/windows/devices/:hardwareId/terminal", remoteTickets.Redeem("terminal"), adminOnly, accessLevel, windowsHandler.HandleAdminTerminal)
	{
		// Unauthenticated: liveness probe and one-time installer download links
		// fetched by the bootstrap script before a device has any credentials.
		public := rest.Group("/windows")
		{
			public.GET("/health", func(c *gin.Context) {
				c.JSON(http.StatusOK, gin.H{"status": "ok"})
			})
			public.GET("/downloads/:downloadToken", windowsHandler.DownloadInstaller)
			public.GET("/public/sso-status", windowsHandler.GetPublicSSOStatus)
			public.GET("/public/auth/login/microsoft", windowsHandler.StartMicrosoftOAuth)
			public.GET("/public/auth/callback/microsoft", windowsHandler.MicrosoftOAuthCallback)
		}

		// Windows agent protocol. Enrollment is public; all other routes require
		// a validated per-device or legacy grace-period token.
		agent := rest.Group("/windows")
		{
			agent.POST("/enroll", windowsHandler.Enroll)
			agent.POST("/token/refresh", windowsHandler.RefreshAgentToken)

			authenticated := agent.Group("", deviceAuth)
			{
				authenticated.POST("/checkin", windowsHandler.Checkin)
				authenticated.POST("/inventory", windowsHandler.Inventory)
				authenticated.POST("/uninstall", windowsHandler.Uninstall)
				authenticated.GET("/commands/poll", windowsHandler.PollCommand)
				authenticated.POST("/commands/:commandId/complete", windowsHandler.CompleteCommand)
				authenticated.POST("/commands/:commandId/result", windowsHandler.SubmitCommandResult)
				authenticated.GET("/devices/:hardwareId/configurations", windowsHandler.GetDeviceConfigurations)
				authenticated.POST("/devices/:hardwareId/policy-enforcement", windowsHandler.ReportPolicyEnforcement)
				authenticated.POST("/devices/:hardwareId/bitlocker-key", windowsHandler.SubmitBitLockerKey)
				authenticated.POST("/devices/:hardwareId/provisioning-complete", windowsHandler.ReportProvisioningComplete)
				authenticated.POST("/devices/:hardwareId/apps/status", windowsHandler.ReportDeviceAppStatus)
				authenticated.POST("/devices/:hardwareId/logs/app-install", windowsHandler.ReportAppInstallLog)
				authenticated.POST("/devices/:hardwareId/logs/file-deployment", windowsHandler.ReportFileDeploymentLog)
			}
		}

		// The agent reads policy and app statuses for its own device. The
		// console uses the same endpoints for the device details page.
		shared := rest.Group("/windows", adminOrAgent, consoleOrDeviceAuth)
		{
			shared.GET("/devices/:hardwareId/effective-config", windowsHandler.GetDeviceEffectiveConfig)
			shared.GET("/devices/:hardwareId/apps/status", windowsHandler.GetDeviceAppStatuses)
		}

		// Console API. Fail-closed: a valid console JWT whose role permits the
		// Windows platform and meets the route's access level is required for
		// every route below.
		admin := rest.Group("/windows", adminOnly, accessLevel)
		{
			admin.GET("/dashboard/summary", windowsHandler.GetDashboardSummary)
			admin.GET("/dashboard/attention-devices", windowsHandler.GetDashboardAttentionDevices)
			admin.GET("/dashboard/app-version-mismatches", windowsHandler.GetDashboardAppVersionMismatches)
			admin.GET("/devices", windowsHandler.ListDevices)
			admin.GET("/devices/:hardwareId", windowsHandler.GetDevice)
			admin.POST("/devices/:hardwareId/agent-recovery", windowsHandler.IssueAgentRecovery)
			admin.POST("/devices/:hardwareId/bitlocker-recovery", windowsHandler.RevealBitLockerRecovery)
			admin.PATCH("/devices/:hardwareId/group", windowsHandler.UpdateDeviceGroupMembership)
			admin.DELETE("/devices/:hardwareId", windowsHandler.DeleteDevice)
			admin.POST("/devices/:hardwareId/commands", windowsHandler.EnqueueCommand)
			admin.GET("/devices/:hardwareId/commands/latest", windowsHandler.GetLatestCommand)
			admin.GET("/devices/:hardwareId/logs", windowsHandler.ListDeviceCommandLogs)
			admin.POST("/remote-session-ticket", remoteTickets.Issue)
			admin.GET("/devices/:hardwareId/services", windowsHandler.GetDeviceServices)
			admin.POST("/devices/:hardwareId/services/refresh", windowsHandler.RefreshDeviceServices)
			admin.POST("/devices/:hardwareId/services/:serviceName/restart", windowsHandler.RestartDeviceService)
			admin.GET("/enrollment-setup", windowsHandler.GetEnrollmentSetup)
			admin.POST("/enrollment-setup/regenerate", windowsHandler.RegenerateEnrollmentSecret)
			admin.GET("/enrollment-provisioning", windowsHandler.GetEnrollmentProvisioning)
			admin.PUT("/enrollment-provisioning", windowsHandler.UpdateEnrollmentProvisioning)
			admin.GET("/enrollment-security", windowsHandler.GetEnrollmentSecurity)
			admin.PUT("/enrollment-security", windowsHandler.UpdateEnrollmentSecurity)
			admin.GET("/autopilot-agent", windowsHandler.GetAutopilotAgent)
			admin.POST("/autopilot-agent/upload", windowsHandler.UploadAutopilotAgent)
			admin.POST("/enrollment-token", windowsHandler.CreateEnrollmentToken)
			admin.GET("/installers/default", windowsHandler.GetDefaultInstaller)
			admin.POST("/installers/default", windowsHandler.RegisterDefaultInstaller)
			admin.POST("/installers/link", windowsHandler.LinkInstaller)
			admin.GET("/configurations", windowsHandler.ListConfigProfiles)
			admin.POST("/configurations", windowsHandler.CreateConfigProfile)
			admin.GET("/configurations/:id", windowsHandler.GetConfigProfile)
			admin.PUT("/configurations/:id", windowsHandler.UpdateConfigProfile)
			admin.DELETE("/configurations/:id", windowsHandler.DeleteConfigProfile)
			admin.GET("/configurations/:id/assignments", windowsHandler.GetConfigProfileAssignments)
			admin.POST("/configurations/:id/assign", windowsHandler.AssignConfigProfile)
			admin.GET("/configurations/:id/apps", windowsHandler.GetConfigProfileApps)
			admin.POST("/configurations/:id/apps", windowsHandler.AssignConfigProfileApps)
			admin.GET("/configurations/:id/policies", windowsHandler.GetConfigProfilePolicies)
			admin.PUT("/configurations/:id/policies", windowsHandler.ReplaceConfigProfilePolicies)
			admin.GET("/configurations/:id/file-deployments", windowsHandler.GetConfigProfileFileDeployments)
			admin.POST("/configurations/:id/file-deployments", windowsHandler.AssignConfigProfileFileDeployments)
			admin.GET("/files", windowsHandler.ListStoredFiles)
			admin.POST("/files/upload", windowsHandler.UploadStoredFile)
			admin.DELETE("/files/:id", windowsHandler.DeleteStoredFile)
			admin.GET("/scripts", windowsHandler.ListPowerShellScripts)
			admin.POST("/scripts", windowsHandler.CreatePowerShellScript)
			admin.GET("/scripts/:id", windowsHandler.GetPowerShellScript)
			admin.PUT("/scripts/:id", windowsHandler.UpdatePowerShellScript)
			admin.DELETE("/scripts/:id", windowsHandler.DeletePowerShellScript)
			admin.GET("/apps", windowsHandler.ListSoftwareApps)
			admin.POST("/applications/upload", windowsHandler.UploadApplication)
			admin.POST("/apps", windowsHandler.CreateSoftwareApp)
			admin.GET("/apps/:id", windowsHandler.GetSoftwareApp)
			admin.GET("/apps/:id/profiles", windowsHandler.GetApplicationProfiles)
			admin.PUT("/apps/:id/profiles", windowsHandler.UpdateApplicationProfiles)
			admin.PUT("/apps/:id", windowsHandler.UpdateSoftwareApp)
			admin.POST("/apps/:id/versions", windowsHandler.CreateApplicationVersion)
			admin.PUT("/apps/:id/versions/:versionId", windowsHandler.UpdateApplicationVersion)
			admin.DELETE("/apps/:id/versions/:versionId", windowsHandler.DeleteApplicationVersion)
			admin.DELETE("/apps/:id", windowsHandler.DeleteSoftwareApp)
			admin.POST("/devices/:hardwareId/apps/:appId/assign", windowsHandler.AssignDeviceApp)
			admin.DELETE("/devices/:hardwareId/apps/:appId/assign", windowsHandler.UnassignDeviceApp)
			admin.POST("/devices/:hardwareId/apps/:appId/retry", windowsHandler.RetryDeviceApp)
			admin.GET("/groups", windowsHandler.ListDeviceGroups)
			admin.GET("/groups/:id", windowsHandler.GetDeviceGroup)
			admin.POST("/groups", windowsHandler.CreateDeviceGroup)
			admin.PUT("/groups/:id", windowsHandler.UpdateDeviceGroup)
			admin.DELETE("/groups/:id", windowsHandler.DeleteDeviceGroup)
			// Role administration writes the scope and level columns that every
			// check above reads, so it takes the stricter console-admin guard.
			admin.GET("/roles", consoleAdmin, windowsHandler.ListRoleMatrix)
			admin.PUT("/roles/:roleId", consoleAdmin, windowsHandler.UpdateRoleMatrix)
			admin.GET("/console/roles", consoleAdmin, windowsHandler.ListConsoleRoles)
			admin.GET("/console/role-permissions", consoleAdmin, windowsHandler.ListConsoleRolePermissions)
			admin.GET("/console/users", consoleAdmin, windowsHandler.ListConsoleUsers)
			admin.GET("/console/user-roles", consoleAdmin, windowsHandler.ListConsoleUserRoles)
			admin.PUT("/console/users", consoleAdmin, windowsHandler.UpsertConsoleUser)
			admin.DELETE("/console/users/:userId", consoleAdmin, windowsHandler.DeleteConsoleUser)
			admin.GET("/console/settings", consoleAdmin, windowsHandler.GetConsoleSettings)
			admin.POST("/android/devices/search", windowsHandler.SearchAndroidDevices)
			admin.GET("/android/devices/number/:number", windowsHandler.GetAndroidDeviceByNumber)
			admin.GET("/me", windowsHandler.GetConsoleProfile)
			admin.GET("/sso-settings", windowsHandler.GetSSOSettings)
			admin.PUT("/sso-settings", windowsHandler.UpdateSSOSettings)
		}

		// Console-wide SSO settings. High access level is enforced by the route
		// policy table; these routes are platform-agnostic like /roles and /me.
		ssoAdmin := rest.Group("/sso", adminOnly, accessLevel)
		{
			ssoAdmin.GET("/settings", windowsHandler.GetSSOSettings)
			ssoAdmin.PUT("/settings", windowsHandler.UpdateSSOSettings)
		}
	}

	// Mirror SSO settings under /api/sso for gateways that prefix console calls
	// with /api instead of /rest.
	apiSSO := router.Group("/api/sso", adminOnly, accessLevel)
	{
		apiSSO.GET("/settings", windowsHandler.GetSSOSettings)
		apiSSO.PUT("/settings", windowsHandler.UpdateSSOSettings)
	}

	// Mirror the console-wide endpoints under /api/windows for gateways and SPA
	// builds that prefix console calls with /api instead of /rest.
	apiAdmin := router.Group("/api/windows", adminOnly, accessLevel)
	{
		apiAdmin.GET("/roles", consoleAdmin, windowsHandler.ListRoleMatrix)
		apiAdmin.PUT("/roles/:roleId", consoleAdmin, windowsHandler.UpdateRoleMatrix)
		apiAdmin.GET("/console/roles", consoleAdmin, windowsHandler.ListConsoleRoles)
		apiAdmin.GET("/console/role-permissions", consoleAdmin, windowsHandler.ListConsoleRolePermissions)
		apiAdmin.GET("/console/users", consoleAdmin, windowsHandler.ListConsoleUsers)
		apiAdmin.GET("/console/user-roles", consoleAdmin, windowsHandler.ListConsoleUserRoles)
		apiAdmin.PUT("/console/users", consoleAdmin, windowsHandler.UpsertConsoleUser)
		apiAdmin.DELETE("/console/users/:userId", consoleAdmin, windowsHandler.DeleteConsoleUser)
		apiAdmin.GET("/console/settings", consoleAdmin, windowsHandler.GetConsoleSettings)
		apiAdmin.POST("/android/devices/search", windowsHandler.SearchAndroidDevices)
		apiAdmin.GET("/android/devices/number/:number", windowsHandler.GetAndroidDeviceByNumber)
		apiAdmin.GET("/me", windowsHandler.GetConsoleProfile)
		apiAdmin.GET("/sso-settings", windowsHandler.GetSSOSettings)
		apiAdmin.PUT("/sso-settings", windowsHandler.UpdateSSOSettings)
	}

	// Android console routes served by Go so SSO sessions do not depend on Java JWT.
	androidAdmin := router.Group("/rest/android", adminOnly, accessLevel)
	{
		androidAdmin.POST("/devices/search", windowsHandler.SearchAndroidDevices)
		androidAdmin.GET("/devices/number/:number", windowsHandler.GetAndroidDeviceByNumber)
	}

	apiAndroid := router.Group("/api/android", adminOnly, accessLevel)
	{
		apiAndroid.POST("/devices/search", windowsHandler.SearchAndroidDevices)
		apiAndroid.GET("/devices/number/:number", windowsHandler.GetAndroidDeviceByNumber)
	}
}

func registerLegacyAndroidRoutes(router *gin.Engine, publicIP gin.HandlerFunc, clientIP middleware.LegacyClientIP, jwtSecret string, sessions *handlers.LegacySessions, mailchimp *legacymarketing.Client) {
	legacy := router.Group("")
	if javaBoolean(os.Getenv("GO_LEGACY_HSTS_ENABLED")) {
		legacy.Use(func(c *gin.Context) {
			c.Header("Strict-Transport-Security", "max-age=31536000")
			c.Next()
		})
	}
	secureEnrollment := javaBoolean(os.Getenv("GO_ANDROID_SECURE_ENROLLMENT"))
	hashSecret := os.Getenv("GO_ANDROID_HASH_SECRET")
	if os.Getenv("GO_LEGACY_CONSOLE_ADMIN_ENABLED") == "true" {
		registerLegacyConsoleAdminRoutes(legacy, publicIP, clientIP, jwtSecret, hashSecret)
	}
	if os.Getenv("GO_LEGACY_TRANSITION_ENABLED") == "true" {
		registerLegacyTransitionRoutes(legacy, publicIP, clientIP, jwtSecret)
	}
	if os.Getenv("GO_LEGACY_FINAL_ENABLED") == "true" {
		registerLegacyFinalRoutes(router, legacy, publicIP, clientIP, jwtSecret, sessions, mailchimp)
	}
	if os.Getenv("GO_ANDROID_LONG_POLLING_ENABLED") == "true" {
		seconds := 60
		if value := os.Getenv("GO_ANDROID_POLLING_TIMEOUT_SECONDS"); value != "" {
			parsed, err := strconv.Atoi(value)
			if err == nil && parsed > 0 && parsed < 3600 {
				seconds = parsed
			} else {
				log.Print("[android-long-poll] invalid polling timeout, using 60 seconds")
			}
		}
		contextPath := strings.TrimRight(os.Getenv("GO_ANDROID_LEGACY_CONTEXT_PATH"), "/")
		longPoll := handlers.AndroidLongPoll(time.Duration(seconds)*time.Second, hashSecret, secureEnrollment, contextPath)
		legacy.GET("/rest/notification/polling/*number", handlers.LegacyPublicCORS, publicIP, longPoll)
	}
	if os.Getenv("GO_ANDROID_FILES_ENABLED") == "true" {
		directory := os.Getenv("GO_ANDROID_FILES_DIR")
		if directory == "" {
			directory = appstorage.FilesDirectory()
		}
		download := handlers.AndroidLegacyDownload(directory, hashSecret, secureEnrollment)
		legacy.GET("/files/*name", publicIP, download)
		legacy.HEAD("/files/*name", publicIP, download)
	}
	if os.Getenv("GO_ANDROID_PUBLIC_PLUGINS_ENABLED") == "true" {
		plugins := legacy.Group("/rest/plugins", handlers.LegacyPublicCORS, publicIP)
		plugins.POST("/devicereset/public/:number", handlers.AndroidFactoryResetAcknowledged.Handler)
		plugins.POST("/devicereset/public/reboot/:number", handlers.AndroidRebootAcknowledged.Handler)
		plugins.POST("/devicereset/public/password/:number", handlers.AndroidPasswordResetAcknowledged.Handler)
		plugins.GET("/devicelog/log/rules/:deviceNumber", handlers.AndroidLegacyLogRules)
		plugins.POST("/devicelog/log/list/:deviceNumber", handlers.AndroidLegacyUploadLogs(clientIP.Resolve))
		plugins.GET("/deviceinfo/deviceinfo-plugin-settings/device/:deviceNumber", handlers.AndroidLegacyDeviceInfoSettings)
		plugins.PUT("/deviceinfo/deviceinfo/public/:deviceNumber", handlers.AndroidLegacyUploadDeviceInfo)
	}
	if os.Getenv("GO_ANDROID_REMOTE_PUBLIC_ENABLED") == "true" {
		remote := legacy.Group("/rest/plugins/deviceremote/public", handlers.LegacyPublicCORS, publicIP)
		remote.POST("/launch/:number", handlers.AndroidLegacyRemoteLaunch)
		remote.POST("/stop/:number", handlers.AndroidLegacyRemoteStop)
		remote.GET("/session/:number", handlers.AndroidLegacyRemoteSession)
		remote.POST("/status/:number", handlers.AndroidLegacyRemoteReport)
	}
	if os.Getenv("GO_ANDROID_CONSOLE_PLUGINS_ENABLED") == "true" {
		consoleIP := clientIP.Allowlist(os.Getenv("GO_LEGACY_CONSOLE_ALLOWED_IPS"))
		console := legacy.Group("/rest/plugins", handlers.LegacyPublicCORS, consoleIP)
		remote := handlers.LegacyAndroidConsolePlugin(jwtSecret, "deviceremote", "plugin_deviceremote_access")
		console.GET("/deviceremote/private/settings", remote(handlers.LegacyAndroidRemoteSettings))
		console.PUT("/deviceremote/private/settings", remote(handlers.LegacyAndroidSaveRemoteSettings))
		console.GET("/deviceremote/private/status/:deviceId", remote(handlers.LegacyAndroidRemoteStatus))
		reset := handlers.LegacyAndroidConsolePlugin(jwtSecret, "devicereset", "plugin_devicereset_access")
		console.GET("/devicereset/private/status/:deviceId", reset(handlers.LegacyAndroidResetStatus))
		info := handlers.LegacyAndroidConsolePlugin(jwtSecret, "deviceinfo", "")
		console.GET("/deviceinfo/deviceinfo-plugin-settings/private", info(handlers.LegacyAndroidConsoleDeviceInfoSettings))
	}
	if os.Getenv("GO_LEGACY_CONSOLE_LOOKUPS_ENABLED") == "true" {
		consoleIP := clientIP.Allowlist(os.Getenv("GO_LEGACY_CONSOLE_ALLOWED_IPS"))
		console := legacy.Group("/rest/private", handlers.LegacyPublicCORS, consoleIP)
		lookup := handlers.LegacyConsoleLookup(jwtSecret, "")
		configurations := handlers.LegacyConsoleLookup(jwtSecret, "configurations")
		searchConfigurations := configurations(handlers.LegacyConfigurationSearch(os.Getenv("GO_ANDROID_BASE_URL")))
		console.GET("/configurations/search", searchConfigurations)
		console.GET("/configurations/search/:value", searchConfigurations)
		console.GET("/configurations/list", lookup(handlers.LegacyConfigurationNames))
		console.POST("/configurations/autocomplete", lookup(handlers.LegacyConfigurationNames))
		console.GET("/groups/search", lookup(handlers.LegacyGroupSearch))
		console.GET("/groups/search/:value", lookup(handlers.LegacyGroupSearch))
		console.POST("/groups/autocomplete", lookup(handlers.LegacyGroupAutocomplete))
		console.GET("/icons/search", lookup(handlers.LegacyIconSearch))
		console.GET("/icons/search/:value", lookup(handlers.LegacyIconSearch))
		console.POST("/devices/autocomplete", lookup(handlers.LegacyDeviceAutocomplete))
	}
	if os.Getenv("GO_LEGACY_CONSOLE_CATALOG_ENABLED") == "true" {
		consoleIP := clientIP.Allowlist(os.Getenv("GO_LEGACY_CONSOLE_ALLOWED_IPS"))
		console := legacy.Group("/rest/private", handlers.LegacyPublicCORS, consoleIP)
		registerLegacyConsoleCatalog(console, jwtSecret)
	}
	if os.Getenv("GO_LEGACY_PUBLIC_LOGO_ENABLED") == "true" {
		legacy.GET("/rest/public/logo", handlers.LegacyPublicCORS, publicIP, handlers.LegacyPublicLogo(os.Getenv("GO_LEGACY_PUBLIC_LOGO_PATH")))
	}
	if os.Getenv("GO_LEGACY_PUBLIC_NAME_ENABLED") == "true" {
		legacy.GET("/rest/public/name", handlers.LegacyPublicCORS, publicIP, handlers.LegacyPublicName(handlers.LegacyBranding{
			AppName:    os.Getenv("GO_LEGACY_PUBLIC_NAME"),
			VendorName: os.Getenv("GO_ANDROID_VENDOR"),
			VendorLink: os.Getenv("GO_LEGACY_VENDOR_LINK"),
			SignupLink: os.Getenv("GO_LEGACY_SIGNUP_LINK"),
			TermsLink:  os.Getenv("GO_LEGACY_TERMS_LINK"),
		}))
	}
}

func legacyOrgAdminRoleID() int {
	orgAdminRoleID := 2
	if value := os.Getenv("GO_LEGACY_ORG_ADMIN_ROLE_ID"); value != "" {
		parsed, err := strconv.ParseInt(value, 10, 32)
		if err != nil || parsed <= 0 {
			log.Print("[legacy-console] invalid organization administrator role ID")
			orgAdminRoleID = 0
		} else {
			orgAdminRoleID = int(parsed)
		}
	}
	return orgAdminRoleID
}

func registerLegacyConsoleCatalog(routes *gin.RouterGroup, jwtSecret string) {
	orgAdminRoleID := legacyOrgAdminRoleID()
	console := handlers.LegacyConsoleLookup(jwtSecret, "")
	apps := handlers.LegacyConsoleLookup(jwtSecret, "applications")
	configurations := handlers.LegacyConsoleLookup(jwtSecret, "configurations")
	appSearch := apps(handlers.LegacyApplicationSearch)
	adminSearch := console(handlers.LegacyAdminApplicationSearch)
	routes.GET("/applications/:id", apps(handlers.LegacyApplicationDetails))
	routes.GET("/applications/:id/versions", apps(handlers.LegacyApplicationVersions))
	routes.GET("/applications/admin/search", adminSearch)
	routes.GET("/applications/admin/search/:value", adminSearch)
	routes.POST("/applications/autocomplete", console(handlers.LegacyApplicationAutocomplete))
	routes.GET("/applications/configurations/:id", apps(handlers.LegacyApplicationConfigurations))
	routes.GET("/applications/search", appSearch)
	routes.GET("/applications/search/:value", appSearch)
	routes.GET("/applications/version/:id/configurations", apps(handlers.LegacyApplicationVersionConfigurations))
	routes.GET("/configurations/applications", console(handlers.LegacyApplicationSearch))
	routes.GET("/configurations/applications/:id", configurations(handlers.LegacyConfigurationApplications))
	routes.GET("/customers/prefix/:prefix/used", console(handlers.LegacyCustomerPrefixUsed))
	routes.POST("/hints/disable", console(handlers.LegacyDisableHints))
	routes.POST("/hints/enable", console(handlers.LegacyEnableHints))
	routes.GET("/hints/history", console(handlers.LegacyHintHistory))
	routes.POST("/hints/history", console(handlers.LegacyMarkHintShown))
	routes.GET("/settings/userRole/:roleId", console(handlers.LegacyRoleSettings))
	routes.GET("/users/roles", console(handlers.LegacyAssignableRoles))
	routes.GET("/roles/all", console(handlers.LegacyRoleManagement(orgAdminRoleID, handlers.LegacyManagedRoles(orgAdminRoleID))))
	routes.GET("/roles/permissions", console(handlers.LegacyRoleManagement(orgAdminRoleID, handlers.LegacyRolePermissions)))
}

func javaBoolean(value string) bool {
	return value == "1" || strings.EqualFold(value, "true")
}
