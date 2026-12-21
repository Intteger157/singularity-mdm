package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/auth"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/handlers"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/middleware"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/models"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/testsupport"
)

// newTestRouter registers the production route table. It panics if the route
// tree conflicts, which is the failure mode the split into agent/admin groups
// could realistically introduce.
func newTestRouter(t *testing.T) *gin.Engine {
	t.Helper()

	gin.SetMode(gin.TestMode)
	router := gin.New()
	// Handlers reached in these tests have no database behind them and panic on
	// the nil connection. Recovery turns that into a 500, matching the
	// gin.Default() stack used in production, so the assertions below stay
	// focused on which middleware ran rather than on handler internals.
	router.Use(gin.Recovery())
	registerRoutes(router, handlers.NewWindowsHandler(), "", nil)
	return router
}

func statusFor(t *testing.T, router *gin.Engine, method, path string) int {
	t.Helper()

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(method, path, nil))
	return recorder.Code
}

func TestRegisterRoutesBuildsRouteTree(t *testing.T) {
	router := newTestRouter(t)

	if len(router.Routes()) == 0 {
		t.Fatal("registerRoutes() produced no routes")
	}
}

// Routes are exercised without a database connection and without a configured
// JWT secret, so the admin middleware short-circuits with 503. That status is a
// reliable marker that the middleware is attached — the handlers themselves
// never return it.
const adminGuardStatus = http.StatusServiceUnavailable

func TestAdminRoutesAreGuarded(t *testing.T) {
	router := newTestRouter(t)

	guarded := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/rest/windows/devices"},
		{http.MethodGet, "/rest/windows/devices/abc123"},
		{http.MethodDelete, "/rest/windows/devices/abc123"},
		{http.MethodPost, "/rest/windows/devices/abc123/commands"},
		{http.MethodGet, "/rest/windows/devices/abc123/logs"},
		{http.MethodGet, "/rest/windows/devices/abc123/services"},
		{http.MethodPost, "/rest/windows/devices/abc123/bitlocker-recovery"},
		{http.MethodPost, "/rest/windows/remote-session-ticket"},
		{http.MethodGet, "/rest/windows/configurations"},
		{http.MethodPost, "/rest/windows/configurations"},
		{http.MethodGet, "/rest/windows/apps"},
		{http.MethodGet, "/rest/windows/files"},
		{http.MethodGet, "/rest/windows/scripts"},
		{http.MethodGet, "/rest/windows/groups"},
		{http.MethodGet, "/rest/windows/roles"},
		{http.MethodPut, "/rest/windows/roles/3"},
		{http.MethodGet, "/api/windows/roles"},
		{http.MethodPut, "/api/windows/roles/3"},
		{http.MethodGet, "/rest/windows/me"},
		{http.MethodGet, "/api/windows/me"},
		{http.MethodGet, "/rest/windows/enrollment-setup"},
		{http.MethodPost, "/rest/windows/enrollment-setup/regenerate"},
		{http.MethodGet, "/rest/windows/enrollment-security"},
		{http.MethodPost, "/rest/windows/enrollment-token"},
		{http.MethodGet, "/rest/windows/autopilot-agent"},
		{http.MethodGet, "/rest/windows/installers/default"},
		{http.MethodGet, "/rest/sso/settings"},
		{http.MethodPut, "/rest/sso/settings"},
		{http.MethodGet, "/api/sso/settings"},
		{http.MethodPut, "/api/sso/settings"},
		{http.MethodGet, "/rest/windows/sso-settings"},
		{http.MethodPut, "/rest/windows/sso-settings"},
		{http.MethodGet, "/api/windows/sso-settings"},
		{http.MethodPut, "/api/windows/sso-settings"},
	}

	for _, route := range guarded {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			if got := statusFor(t, router, route.method, route.path); got != adminGuardStatus {
				t.Errorf("status = %d, want %d (admin middleware missing)", got, adminGuardStatus)
			}
		})
	}
}

func TestOperatorRelaysRequireSessionTicket(t *testing.T) {
	router := newTestRouter(t)
	for _, path := range []string{
		"/rest/windows/devices/abc123/terminal",
		"/api/terminal/admin",
		"/api/terminal/operator",
		"/api/taskmgr/admin",
		"/api/filexplorer/admin",
	} {
		if got := statusFor(t, router, http.MethodGet, path+"?token=legacy-query-token"); got != http.StatusUnauthorized {
			t.Errorf("%s status = %d, want 401", path, got)
		}
	}
}

// isOperatorRelayPath spots the console-facing halves of the remote-session
// relays. The agent halves carry an enrollment token instead of a console JWT and
// are authorised inside their handlers.
func isOperatorRelayPath(path string) bool {
	if strings.HasSuffix(path, "/agent") || strings.HasSuffix(path, "/client") {
		return false
	}
	return strings.Contains(path, "/terminal") ||
		strings.Contains(path, "/taskmgr") ||
		strings.Contains(path, "/filexplorer")
}

func TestOperatorRelayRoutesRequireEngineerLevel(t *testing.T) {
	// Walks the real route table rather than a hand-written list, so a relay added
	// later is classified before it ships. These routes are GETs — a WebSocket
	// handshake is — and would otherwise read as harmless to an Observer.
	router := newTestRouter(t)

	checked := 0
	for _, route := range router.Routes() {
		if !isOperatorRelayPath(route.Path) {
			continue
		}
		checked++

		got := middleware.MinimumAccessLevelFor(route.Method, route.Path)
		if got != models.AccessLevelHigh {
			t.Errorf("%s %s requires %q, want %q: remote sessions must not be reachable below the Engineer level",
				route.Method, route.Path, got, models.AccessLevelHigh)
		}
	}

	if checked == 0 {
		t.Fatal("no operator relay routes matched — isOperatorRelayPath is out of date")
	}
}

func TestAgentRoutesKeepTheirOwnAuth(t *testing.T) {
	router := newTestRouter(t)

	// The agent protocol must never hit the console JWT middleware, otherwise
	// enrolled devices would stop checking in.
	agentRoutes := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/rest/windows/enroll"},
		{http.MethodPost, "/rest/windows/token/refresh"},
		{http.MethodPost, "/rest/windows/checkin"},
		{http.MethodPost, "/rest/windows/inventory"},
		{http.MethodPost, "/rest/windows/uninstall"},
		{http.MethodGet, "/rest/windows/commands/poll"},
		{http.MethodPost, "/rest/windows/commands/7/complete"},
		{http.MethodPost, "/rest/windows/commands/7/result"},
		{http.MethodGet, "/rest/windows/devices/abc123/configurations"},
		{http.MethodPost, "/rest/windows/devices/abc123/policy-enforcement"},
		{http.MethodPost, "/rest/windows/devices/abc123/bitlocker-key"},
		{http.MethodPost, "/rest/windows/devices/abc123/apps/status"},
		{http.MethodPost, "/rest/windows/devices/abc123/logs/app-install"},
		{http.MethodPost, "/rest/windows/devices/abc123/logs/file-deployment"},
	}

	for _, route := range agentRoutes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			if got := statusFor(t, router, route.method, route.path); got == adminGuardStatus {
				t.Errorf("status = %d: agent route is behind the console JWT middleware", got)
			}
		})
	}
}

func TestPublicRoutesNeedNoCredentials(t *testing.T) {
	router := newTestRouter(t)

	if got := statusFor(t, router, http.MethodGet, "/rest/windows/health"); got != http.StatusOK {
		t.Errorf("health status = %d, want %d", got, http.StatusOK)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/rest/windows/enroll", nil))
	if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "Enrollment security is not configured.") {
		t.Errorf("bootstrap script status = %d body = %q", response.Code, response.Body.String())
	}
}

func TestSharedDeviceReadsRejectAnonymousCallers(t *testing.T) {
	router := newTestRouter(t)

	for _, path := range []string{"effective-config", "apps/status"} {
		if got := statusFor(t, router, http.MethodGet, "/rest/windows/devices/abc123/"+path); got != http.StatusUnauthorized {
			t.Errorf("%s status = %d, want 401", path, got)
		}
	}
}

func TestAgentReadsOnlyOwnAppStatuses(t *testing.T) {
	database := testsupport.OpenSchema(t, "it_agent_app_status")
	if err := database.AutoMigrate(&models.WindowsDevice{}, &models.WindowsProfileDevice{},
		&models.WindowsDeviceApp{}, &models.DeviceAppStatus{}); err != nil {
		t.Fatal(err)
	}
	previous := db.DB
	db.DB = database
	t.Cleanup(func() { db.DB = previous })

	token, hash, err := auth.GenerateAgentToken()
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Create(&models.WindowsDevice{HardwareID: "device-a", AgentTokenHash: hash}).Error; err != nil {
		t.Fatal(err)
	}
	router := newTestRouter(t)
	for _, tc := range []struct {
		id, credential string
		want           int
	}{
		{"device-a", token, http.StatusOK},
		{"device-a", "invalid", http.StatusUnauthorized},
		{"device-b", token, http.StatusForbidden},
	} {
		req := httptest.NewRequest(http.MethodGet, "/rest/windows/devices/"+tc.id+"/apps/status", nil)
		req.Header.Set("Authorization", "Bearer "+tc.credential)
		req.Header.Set("X-Device-Id", "device-a")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("GET app statuses for %s returned %d, want %d: %s", tc.id, rec.Code, tc.want, rec.Body.String())
		}
	}
}

func TestGoConsoleCurrentUserIsOptInAndMethodSpecific(t *testing.T) {
	const path = "/rest/private/users/current"
	t.Setenv("GO_CONSOLE_LOGIN_ENABLED", "false")
	disabled := newTestRouter(t)
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		if got := statusFor(t, disabled, method, path); got != http.StatusNotFound {
			t.Fatalf("disabled %s current user status = %d, want 404", method, got)
		}
	}

	t.Setenv("GO_CONSOLE_LOGIN_ENABLED", "true")
	enabled := newTestRouter(t)
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		if got := statusFor(t, enabled, method, path); got != http.StatusForbidden {
			t.Fatalf("anonymous %s current user status = %d, want 403", method, got)
		}
	}
	if got := statusFor(t, enabled, http.MethodDelete, path); got != http.StatusNotFound {
		t.Fatalf("DELETE current user status = %d, want 404", got)
	}
}

func TestGoAndroidSyncIsOptInAndAppliesIPRestrictions(t *testing.T) {
	for _, path := range []string{"/rest/public/sync/applicationSettings/device1", "/rest/public/sync/info"} {
		t.Run(path, func(t *testing.T) {
			t.Setenv("GO_ANDROID_SYNC_ENABLED", "false")
			if got := statusFor(t, newTestRouter(t), http.MethodPost, path); got != http.StatusNotFound {
				t.Fatalf("disabled Android sync status = %d, want 404", got)
			}

			t.Setenv("GO_ANDROID_SYNC_ENABLED", "true")
			t.Setenv("GO_LEGACY_DEVICE_ALLOWED_IPS", "198.51.100.0/24")
			t.Setenv("GO_LEGACY_TRUSTED_PROXIES", "192.0.2.10")
			router := newTestRouter(t)
			for _, tt := range []struct {
				peer, forwarded string
				status          int
			}{
				{"198.51.100.5:1234", "", http.StatusBadRequest},
				{"192.0.2.10:1234", "198.51.100.5", http.StatusBadRequest},
				{"192.0.2.11:1234", "198.51.100.5", http.StatusForbidden},
				{"192.0.2.10:1234", "203.0.113.5", http.StatusForbidden},
				{"192.0.2.10:1234", "198.51.100.5,203.0.113.5", http.StatusForbidden},
			} {
				req := httptest.NewRequest(http.MethodPost, path, nil)
				req.RemoteAddr = tt.peer
				if tt.forwarded != "" {
					req.Header.Set("X-Real-IP", tt.forwarded)
				}
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				if rec.Code != tt.status {
					t.Errorf("peer %s, forwarded %q returned %d, want %d", tt.peer, tt.forwarded, rec.Code, tt.status)
				}
			}
		})
	}
}

func TestGoAndroidConfigurationRoutes(t *testing.T) {
	const path = "/rest/public/sync/configuration/device1"
	t.Setenv("GO_ANDROID_SYNC_ENABLED", "true")
	t.Setenv("GO_ANDROID_CONFIGURATION_ENABLED", "false")
	disabled := newTestRouter(t)
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		if got := statusFor(t, disabled, method, path); got != http.StatusNotFound {
			t.Fatalf("disabled %s configuration status = %d, want 404", method, got)
		}
	}

	t.Setenv("GO_ANDROID_SYNC_ENABLED", "false")
	t.Setenv("GO_ANDROID_CONFIGURATION_ENABLED", "true")
	t.Setenv("GO_ANDROID_BASE_URL", "https://mdm.example.test")
	t.Setenv("GO_ANDROID_HASH_SECRET", "fixture-only-secret")
	t.Setenv("GO_ANDROID_SECURE_ENROLLMENT", "1")
	t.Setenv("GO_LEGACY_DEVICE_ALLOWED_IPS", "198.51.100.0/24")
	t.Setenv("GO_LEGACY_TRUSTED_PROXIES", "192.0.2.10")
	router := newTestRouter(t)
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		for _, tt := range []struct {
			peer, forwarded string
			status          int
		}{
			{"198.51.100.5:1234", "", http.StatusOK},
			{"192.0.2.10:1234", "198.51.100.5", http.StatusOK},
			{"192.0.2.11:1234", "198.51.100.5", http.StatusForbidden},
		} {
			req := httptest.NewRequest(method, path, nil)
			req.RemoteAddr = tt.peer
			if tt.forwarded != "" {
				req.Header.Set("X-Real-IP", tt.forwarded)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tt.status || tt.status == http.StatusOK && !strings.Contains(rec.Body.String(), `"error.permission.denied"`) {
				t.Errorf("%s peer %s, forwarded %q returned %d %s, want %d", method, tt.peer, tt.forwarded, rec.Code, rec.Body.String(), tt.status)
			}
		}
	}
}

func TestGoAndroidNotificationPollingIsOptIn(t *testing.T) {
	t.Setenv("GO_ANDROID_LONG_POLLING_ENABLED", "false")
	const path = "/rest/notifications/device/device1"
	t.Setenv("GO_ANDROID_NOTIFICATION_POLLING_ENABLED", "false")
	if got := statusFor(t, newTestRouter(t), http.MethodGet, path); got != http.StatusNotFound {
		t.Fatalf("disabled notification poll status = %d, want 404", got)
	}

	t.Setenv("GO_ANDROID_NOTIFICATION_POLLING_ENABLED", "true")
	router := newTestRouter(t)
	if got := statusFor(t, router, http.MethodGet, path); got != http.StatusOK {
		t.Fatalf("enabled notification poll status = %d, want 200", got)
	}
	if got := statusFor(t, router, http.MethodGet, "/rest/notification/polling/device1"); got != http.StatusNotFound {
		t.Fatalf("long poll status = %d, want 404", got)
	}
}

func TestLegacyAndroidBatchIsOptInAndUsesDeviceAllowlist(t *testing.T) {
	flags := []string{"GO_ANDROID_LONG_POLLING_ENABLED", "GO_ANDROID_FILES_ENABLED",
		"GO_ANDROID_PUBLIC_PLUGINS_ENABLED", "GO_LEGACY_PUBLIC_NAME_ENABLED"}
	routes := []struct{ method, path string }{
		{"GET", "/rest/notification/polling/device1"},
		{"GET", "/files/launcher.apk"},
		{"HEAD", "/files/launcher.apk"},
		{"POST", "/rest/plugins/devicereset/public/device1"},
		{"POST", "/rest/plugins/devicereset/public/reboot/device1"},
		{"POST", "/rest/plugins/devicereset/public/password/device1"},
		{"GET", "/rest/plugins/devicelog/log/rules/device1"},
		{"POST", "/rest/plugins/devicelog/log/list/device1"},
		{"GET", "/rest/plugins/deviceinfo/deviceinfo-plugin-settings/device/device1"},
		{"PUT", "/rest/plugins/deviceinfo/deviceinfo/public/device1"},
		{"GET", "/rest/public/name"},
	}
	for _, flag := range flags {
		t.Setenv(flag, "false")
	}
	router := newTestRouter(t)
	for _, route := range routes {
		if got := statusFor(t, router, route.method, route.path); got != http.StatusNotFound {
			t.Errorf("disabled %s %s status = %d, want 404", route.method, route.path, got)
		}
	}
	for _, flag := range flags {
		t.Setenv(flag, "true")
	}
	t.Setenv("GO_LEGACY_DEVICE_ALLOWED_IPS", "192.0.2.1")
	t.Setenv("GO_LEGACY_TRUSTED_PROXIES", "")
	t.Setenv("GO_LEGACY_PUBLIC_NAME", "Fixture MDM")
	t.Setenv("GO_LEGACY_HSTS_ENABLED", "true")
	router = newTestRouter(t)
	for _, route := range routes {
		request := httptest.NewRequest(route.method, route.path, nil)
		request.RemoteAddr = "198.51.100.5:1234"
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusForbidden {
			t.Errorf("%s %s status = %d without matching IP, want 403", route.method, route.path, response.Code)
		}
	}
	request := httptest.NewRequest("GET", "/rest/public/name", nil)
	request.RemoteAddr = "192.0.2.1:1234"
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Header().Get("Access-Control-Allow-Origin") != "*" ||
		response.Header().Get("Strict-Transport-Security") != "max-age=31536000" ||
		!strings.Contains(response.Body.String(), `"appName":"Fixture MDM"`) {
		t.Fatalf("unexpected name response %d %s with %v", response.Code, response.Body.String(), response.Header())
	}
}

func TestGoConsoleLoginIsOptIn(t *testing.T) {
	const path = "/rest/public/jwt/login"
	t.Setenv("GO_CONSOLE_LOGIN_ENABLED", "false")
	if got := statusFor(t, newTestRouter(t), http.MethodPost, path); got != http.StatusNotFound {
		t.Fatalf("disabled console login status = %d, want 404", got)
	}

	t.Setenv("GO_CONSOLE_LOGIN_ENABLED", "true")
	if got := statusFor(t, newTestRouter(t), http.MethodPost, path); got != http.StatusBadRequest {
		t.Fatalf("enabled console login status = %d, want 400 for empty request", got)
	}
}

func TestLegacyRemoteBatchOptInAndIPRules(t *testing.T) {
	routes := []struct{ method, path, flag, ip string }{
		{"POST", "/rest/plugins/deviceremote/public/launch/phone", "GO_ANDROID_REMOTE_PUBLIC_ENABLED", "192.0.2.1"},
		{"POST", "/rest/plugins/deviceremote/public/stop/phone", "GO_ANDROID_REMOTE_PUBLIC_ENABLED", "192.0.2.1"},
		{"GET", "/rest/plugins/deviceremote/public/session/phone", "GO_ANDROID_REMOTE_PUBLIC_ENABLED", "192.0.2.1"},
		{"POST", "/rest/plugins/deviceremote/public/status/phone", "GO_ANDROID_REMOTE_PUBLIC_ENABLED", "192.0.2.1"},
		{"GET", "/rest/plugins/deviceremote/private/settings", "GO_ANDROID_CONSOLE_PLUGINS_ENABLED", "192.0.2.2"},
		{"PUT", "/rest/plugins/deviceremote/private/settings", "GO_ANDROID_CONSOLE_PLUGINS_ENABLED", "192.0.2.2"},
		{"GET", "/rest/plugins/deviceremote/private/status/1", "GO_ANDROID_CONSOLE_PLUGINS_ENABLED", "192.0.2.2"},
		{"GET", "/rest/plugins/devicereset/private/status/1", "GO_ANDROID_CONSOLE_PLUGINS_ENABLED", "192.0.2.2"},
		{"GET", "/rest/plugins/deviceinfo/deviceinfo-plugin-settings/private", "GO_ANDROID_CONSOLE_PLUGINS_ENABLED", "192.0.2.2"},
		{"GET", "/rest/public/logo", "GO_LEGACY_PUBLIC_LOGO_ENABLED", "192.0.2.1"},
	}
	for _, route := range routes {
		t.Setenv(route.flag, "false")
	}
	router := newTestRouter(t)
	for _, route := range routes {
		if got := statusFor(t, router, route.method, route.path); got != http.StatusNotFound {
			t.Errorf("disabled %s %s status = %d, want 404", route.method, route.path, got)
		}
		t.Setenv(route.flag, "true")
	}
	t.Setenv("GO_LEGACY_DEVICE_ALLOWED_IPS", "192.0.2.1")
	t.Setenv("GO_LEGACY_CONSOLE_ALLOWED_IPS", "192.0.2.2")
	t.Setenv("GO_LEGACY_TRUSTED_PROXIES", "")
	t.Setenv("GO_LEGACY_HSTS_ENABLED", "true")
	t.Setenv("GO_LEGACY_PUBLIC_LOGO_PATH", "")
	router = newTestRouter(t)
	for _, route := range routes {
		wrongIP := "192.0.2.2"
		if route.ip == wrongIP {
			wrongIP = "192.0.2.1"
		}
		request := httptest.NewRequest(route.method, route.path, nil)
		request.RemoteAddr = wrongIP + ":1234"
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusForbidden || response.Header().Get("Strict-Transport-Security") != "max-age=31536000" {
			t.Errorf("%s %s with wrong IP = %d, %v", route.method, route.path, response.Code, response.Header())
		}

		request = httptest.NewRequest(route.method, route.path, nil)
		request.RemoteAddr = route.ip + ":1234"
		response = httptest.NewRecorder()
		router.ServeHTTP(response, request)
		want := http.StatusOK
		if route.path == "/rest/public/logo" {
			want = http.StatusTemporaryRedirect
		} else if route.flag == "GO_ANDROID_CONSOLE_PLUGINS_ENABLED" {
			want = http.StatusForbidden
		}
		if response.Code != want {
			t.Errorf("%s %s with matching IP = %d, want %d", route.method, route.path, response.Code, want)
		}
	}
}

func TestLegacyConsoleLookupRoutesOptInAndIPRules(t *testing.T) {
	const secret = "legacy-console-lookup-test"
	t.Setenv("GO_LEGACY_CONSOLE_LOOKUPS_ENABLED", "false")
	t.Setenv("GO_LEGACY_CONSOLE_ALLOWED_IPS", "192.0.2.2")
	t.Setenv("GO_LEGACY_TRUSTED_PROXIES", "")
	disabled := newTestRouter(t)
	t.Setenv("GO_LEGACY_CONSOLE_LOOKUPS_ENABLED", "true")
	enabled := gin.New()
	registerRoutes(enabled, handlers.NewWindowsHandler(), secret, nil)
	token, err := auth.MintConsoleJWT(secret, "operator", "current", false)
	if err != nil {
		t.Fatal(err)
	}
	routes := []struct{ method, path string }{
		{"GET", "/rest/private/configurations/search"},
		{"GET", "/rest/private/configurations/search/test"},
		{"GET", "/rest/private/configurations/list"},
		{"POST", "/rest/private/configurations/autocomplete"},
		{"GET", "/rest/private/groups/search"},
		{"GET", "/rest/private/groups/search/test"},
		{"POST", "/rest/private/groups/autocomplete"},
		{"GET", "/rest/private/icons/search"},
		{"GET", "/rest/private/icons/search/test"},
		{"POST", "/rest/private/devices/autocomplete"},
	}
	for _, route := range routes {
		if got := statusFor(t, disabled, route.method, route.path); got != http.StatusNotFound {
			t.Errorf("disabled %s %s status = %d, want 404", route.method, route.path, got)
		}
		for _, test := range []struct {
			ip, authorization string
			want              int
		}{
			{"192.0.2.1", "Bearer " + token, http.StatusForbidden},
			{"192.0.2.2", "", http.StatusForbidden},
			{"192.0.2.2", "Bearer " + token, http.StatusServiceUnavailable},
		} {
			request := httptest.NewRequest(route.method, route.path, nil)
			request.RemoteAddr = test.ip + ":1234"
			request.Header.Set("Authorization", test.authorization)
			response := httptest.NewRecorder()
			enabled.ServeHTTP(response, request)
			if response.Code != test.want {
				t.Errorf("%s %s from %s returned %d, want %d", route.method, route.path, test.ip, response.Code, test.want)
			}
		}
	}
}
