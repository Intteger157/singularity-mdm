package main

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/handlers"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/legacymarketing"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/middleware"
	appstorage "github.com/Intteger157/singularity-mdm/server-windows/internal/storage"
)

func configureLegacySessions() (*handlers.LegacySessions, error) {
	var key []byte
	if filename := os.Getenv("GO_LEGACY_RSA_KEY_PATH"); filename != "" {
		var err error
		key, err = os.ReadFile(filename)
		if err != nil {
			return nil, err
		}
	}
	return handlers.NewLegacySessions(os.Getenv("GO_ANDROID_BASE_URL"), os.Getenv("GO_ANDROID_LEGACY_CONTEXT_PATH"), key)
}

func configureMailchimp() (*legacymarketing.Client, error) {
	if os.Getenv("GO_LEGACY_FINAL_ENABLED") != "true" && os.Getenv("GO_MDM_STANDALONE") != "true" {
		return nil, nil
	}
	return legacymarketing.NewClient(os.Getenv("GO_LEGACY_MAILCHIMP_URL"),
		os.Getenv("GO_LEGACY_MAILCHIMP_BASIC_KEY"), os.Getenv("GO_LEGACY_MAILCHIMP_AUDIENCE_ID"))
}

func registerLegacyFinalRoutes(router *gin.Engine, legacy *gin.RouterGroup, publicIP gin.HandlerFunc, clientIP middleware.LegacyClientIP, jwtSecret string, sessions *handlers.LegacySessions, mailchimp *legacymarketing.Client) {
	consoleIP := clientIP.Allowlist(os.Getenv("GO_LEGACY_CONSOLE_ALLOWED_IPS"))
	private := legacy.Group("", handlers.LegacyPublicCORS, consoleIP, handlers.LegacyAuditIP(clientIP.Resolve))
	public := legacy.Group("", handlers.LegacyPublicCORS, publicIP)
	accountPublic := legacy.Group("", handlers.LegacyPublicCORS, consoleIP)
	console := handlers.LegacyConsoleLookup(jwtSecret, "")
	files := handlers.LegacyFileWrites{
		LegacyConsoleFiles: handlers.LegacyConsoleFiles{
			Directory: legacyDirectory("GO_LEGACY_FILE_WRITE_DIR", appstorage.FilesDirectory()),
			BaseURL:   strings.TrimRight(os.Getenv("GO_ANDROID_BASE_URL"), "/"),
		},
		TempDir: legacyDirectory("GO_LEGACY_UPLOAD_TEMP_DIR", filepath.Join(os.TempDir(), "hmdm-go-uploads")),
	}
	editFiles := handlers.LegacyConsoleLookup(jwtSecret, "edit_files")
	editApps := handlers.LegacyConsoleLookup(jwtSecret, "edit_applications")
	editVersions := handlers.LegacyConsoleLookup(jwtSecret, "edit_application_versions")
	customers := handlers.LegacyCustomerWrites{
		Directory: files.Directory, OrgAdminRoleID: legacyOrgAdminRoleID(), Mailchimp: mailchimp, BaseURL: files.BaseURL,
	}
	mail := handlers.LegacyMail{
		Address: os.Getenv("GO_LEGACY_SMTP_ADDRESS"), From: os.Getenv("GO_LEGACY_SMTP_FROM"),
		Username: os.Getenv("GO_LEGACY_SMTP_USER"), Password: os.Getenv("GO_LEGACY_SMTP_PASSWORD"), BaseURL: files.BaseURL,
		AppName:  os.Getenv("GO_LEGACY_PUBLIC_NAME"),
		StartTLS: javaBoolean(os.Getenv("GO_LEGACY_SMTP_STARTTLS")), ImplicitTLS: javaBoolean(os.Getenv("GO_LEGACY_SMTP_IMPLICIT_TLS")),
		Templates: handlers.LegacyMailTemplates{
			Directory:             os.Getenv("GO_LEGACY_MAIL_TEMPLATE_DIR"),
			RecoverySubject:       os.Getenv("GO_LEGACY_MAIL_RECOVERY_SUBJECT"),
			RecoveryBody:          os.Getenv("GO_LEGACY_MAIL_RECOVERY_BODY"),
			SignupSubject:         os.Getenv("GO_LEGACY_MAIL_SIGNUP_SUBJECT"),
			SignupBody:            os.Getenv("GO_LEGACY_MAIL_SIGNUP_BODY"),
			SignupCompleteSubject: os.Getenv("GO_LEGACY_MAIL_SIGNUP_COMPLETE_SUBJECT"),
			SignupCompleteBody:    os.Getenv("GO_LEGACY_MAIL_SIGNUP_COMPLETE_BODY"),
		},
	}
	recovery := handlers.NewLegacyAccountRecovery(mail, customers, legacySignupOptions())
	accountPublic.GET("/rest/public/passwordReset/canRecover", recovery.CanRecover)
	accountPublic.GET("/rest/public/passwordReset/recover/:username", recovery.Recover)
	accountPublic.GET("/rest/public/passwordReset/settings/:token", recovery.ResetSettings)
	accountPublic.POST("/rest/public/passwordReset/reset", recovery.ResetPassword)
	accountPublic.GET("/rest/public/signup/canSignup", recovery.CanSignup)
	accountPublic.POST("/rest/public/signup/verifyEmail", recovery.VerifyEmail)
	accountPublic.GET("/rest/public/signup/verifyToken/:token", recovery.VerifyToken)
	accountPublic.POST("/rest/public/signup/complete", recovery.Complete)
	private.PUT("/rest/private/customers", console(customers.Save))
	private.DELETE("/rest/private/customers/:id", console(customers.Delete))
	if sessions != nil {
		accountPublic.POST("/rest/public/auth/login", sessions.Login(jwtSecret))
		accountPublic.POST("/rest/public/auth/logout", sessions.Logout)
		accountPublic.GET("/rest/public/auth/options", sessions.Options(recovery.SignupEnabled(), mail.Enabled()))
		private.GET("/rest/private/users/impersonate/:id", console(sessions.Impersonate(customers.OrgAdminRoleID, false)))
		private.GET("/rest/private/customers/impersonate/:id", console(sessions.Impersonate(customers.OrgAdminRoleID, true)))
	}
	private.GET("/rest/private/applications/admin/common/:id", console(files.MakeApplicationCommon))
	updates := handlers.LegacyUpdates{Files: files, Catalog: os.Getenv("GO_LEGACY_UPDATE_CATALOG_DIR")}
	private.GET("/rest/private/update/check", console(updates.Check))
	private.POST("/rest/private/update", console(updates.Apply))
	private.POST("/rest/private/web-ui-files", editFiles(files.UploadApplication))
	private.PUT("/rest/private/applications/android", editApps(files.SaveAndroidApplication))
	private.PUT("/rest/private/applications/versions", editVersions(files.SaveAndroidVersion))
	public.POST("/rest/public/applications/upload", files.DeviceApplicationUpload(os.Getenv("GO_ANDROID_HASH_SECRET")))
	private.GET("/rest/private/summary/devices", console(handlers.LegacyDeviceSummary))
	receiptNetworks := strings.TrimSpace(os.Getenv("GO_LEGACY_MESSAGE_RECEIPT_ALLOWED_IPS"))
	public.GET("/rest/plugins/messaging/public/status/:id/:status",
		clientIP.Allowlist(receiptNetworks), handlers.LegacyMessageReceipt(receiptNetworks != ""))
	public.GET("/rest/public/files/:filePath", func(c *gin.Context) {
		c.Status(http.StatusGone)
	})
	legacy.GET("/rest/swagger.json", consoleIP, legacySwagger(router, false))
	legacy.GET("/rest/swagger.yaml", consoleIP, legacySwagger(router, true))
}

func legacySignupOptions() handlers.LegacySignupOptions {
	intOption := func(name string, fallback int) int {
		if value, err := strconv.Atoi(os.Getenv(name)); err == nil && value >= 0 {
			return value
		}
		return fallback
	}
	var configurations []int
	for _, part := range strings.Split(os.Getenv("GO_LEGACY_SIGNUP_CONFIG_IDS"), ",") {
		if id, err := strconv.Atoi(strings.TrimSpace(part)); err == nil && id > 0 {
			configurations = append(configurations, id)
		}
	}
	return handlers.LegacySignupOptions{
		Enabled: javaBoolean(os.Getenv("GO_LEGACY_SIGNUP_ENABLED")), CopyDesign: javaBoolean(os.Getenv("GO_LEGACY_SIGNUP_COPY_DESIGN")),
		DeviceLimit: intOption("GO_LEGACY_SIGNUP_DEVICE_LIMIT", 3), SizeLimit: intOption("GO_LEGACY_SIGNUP_SIZE_LIMIT", 100),
		ExpiryDays: intOption("GO_LEGACY_SIGNUP_EXPIRY_DAYS", 365), DeviceConfigurationID: intOption("GO_LEGACY_SIGNUP_DEVICE_CONFIG_ID", 0),
		ConfigurationIDs: configurations, AdminEmail: os.Getenv("GO_LEGACY_SIGNUP_ADMIN_EMAIL"), SupportEmail: os.Getenv("GO_LEGACY_SIGNUP_SUPPORT_EMAIL"),
	}
}

var legacySwaggerPathParam = regexp.MustCompile(`[:*]([a-zA-Z0-9_]+)`)

func legacySwagger(router *gin.Engine, yaml bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		paths := map[string]map[string]any{}
		for _, route := range router.Routes() {
			path, legacy := strings.CutPrefix(route.Path, "/rest/")
			if !legacy || strings.HasPrefix(path, "swagger.") {
				continue
			}
			switch strings.SplitN(path, "/", 2)[0] {
			case "windows", "android", "sso", "auth":
				continue
			}
			parameters := make([]gin.H, 0)
			for _, match := range legacySwaggerPathParam.FindAllStringSubmatch(path, -1) {
				parameters = append(parameters, gin.H{"name": match[1], "in": "path", "required": true, "type": "string"})
			}
			key := "/" + legacySwaggerPathParam.ReplaceAllString(path, "{$1}")
			if paths[key] == nil {
				paths[key] = map[string]any{}
			}
			operation := gin.H{
				"responses": gin.H{"default": gin.H{"description": "Headwind MDM API response"}},
			}
			if len(parameters) > 0 {
				operation["parameters"] = parameters
			}
			if strings.Contains(key, "/private/") || strings.HasPrefix(key, "/private/") {
				operation["security"] = []gin.H{{"Bearer Token": []string{}}}
			}
			if key == "/public/files/{filePath}" {
				operation["deprecated"] = true
				operation["responses"] = gin.H{"410": gin.H{"description": "Use the device file download URL under /files/."}}
			}
			paths[key][strings.ToLower(route.Method)] = operation
		}
		spec := gin.H{
			"swagger": "2.0", "info": gin.H{"title": "Headwind MDM API", "version": "0.0.2"},
			"basePath":            strings.TrimRight(os.Getenv("GO_ANDROID_LEGACY_CONTEXT_PATH"), "/") + "/rest",
			"paths":               paths,
			"securityDefinitions": gin.H{"Bearer Token": gin.H{"type": "apiKey", "name": "Authorization", "in": "header"}},
		}
		if yaml {
			c.YAML(http.StatusOK, spec)
			return
		}
		c.JSON(http.StatusOK, spec)
	}
}
