package handlers

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/auth"
)

func TestAndroidLegacyRemoteDeviceRoutes(t *testing.T) {
	database := legacyAndroidFixture(t, "it_android_legacy_remote",
		"testdata/liquibase/deviceremote.changelog.xml")
	execLegacyFixture(t, database, `
		INSERT INTO plugin_deviceremote_settings (customerid, serverurl, serversecret)
		VALUES (2, '  https://example.test/remote  ', 'private-secret');
		INSERT INTO plugin_deviceremote_session (customerid, deviceid, sessionid, password, status, requestedat, updatedat)
		VALUES (2, 10, 'room1234', 'pin1', 'pending', 100, 100);
	`)
	router := gin.New()
	router.GET("/session/:number", AndroidLegacyRemoteSession)
	router.POST("/status/:number", AndroidLegacyRemoteReport)
	router.POST("/launch/:number", AndroidLegacyRemoteLaunch)
	router.POST("/stop/:number", AndroidLegacyRemoteStop)
	request := func(method, path, body string) (string, http.Header) {
		t.Helper()
		response := serveLegacyFixture(router, method, path, body, nil)
		if response.Code != http.StatusOK {
			t.Fatalf("%s %s: %d %s", method, path, response.Code, response.Body)
		}
		return response.Body.String(), response.Header()
	}
	state := func(wantStatus, wantAgentStatus string) {
		t.Helper()
		var actual struct {
			Status, Agent string
			Updated       int64
		}
		if err := database.Raw(`SELECT status, agentstatus AS agent, updatedat AS updated
			FROM plugin_deviceremote_session WHERE deviceid = 10`).Scan(&actual).Error; err != nil ||
			actual.Status != wantStatus || actual.Agent != wantAgentStatus || actual.Updated <= 100 {
			t.Fatalf("unexpected stored state %+v, error %v", actual, err)
		}
	}
	body, headers := request("GET", "/session/phone", "")
	var response struct{ Data androidRemoteSessionView }
	if err := json.Unmarshal([]byte(body), &response); err != nil {
		t.Fatal(err)
	}
	view := response.Data
	if view.Status != "pending" || view.SessionID == nil || *view.SessionID != "room1234" ||
		view.Password == nil || *view.Password != "pin1" || view.RequestedAt == nil || *view.RequestedAt != 100 ||
		view.ViewerURL == nil || *view.ViewerURL != "https://example.test/remote/?session=room1234&pin=pin1" ||
		headers.Get("Cache-Control") != "no-store" || strings.Contains(body, "private-secret") {
		t.Fatalf("unexpected session response %s (%v)", body, headers)
	}
	request("POST", "/launch/old%20phone", `{"deviceId":"phone"}`)
	state("launched", "launched")
	request("POST", "/status/phone", `{"sessionId":"room1234","agentStatus":" ready "}`)
	request("POST", "/status/phone", `{"sessionId":"room1234","agentStatus":"connected"}`)
	state("active", "ready")
	body, _ = request("POST", "/status/phone", `{"sessionId":"stale","agentStatus":"failed"}`)
	if !strings.Contains(body, "Session mismatch") || strings.Contains(body, "room1234") {
		t.Fatalf("unexpected stale-session response %s", body)
	}
	state("active", "ready")
	request("POST", "/stop/phone", "")
	state("idle", "stopped")
	body, _ = request("GET", "/session/phone", "")
	if !strings.Contains(body, noAndroidRemoteSession) {
		t.Fatalf("unexpected inactive-session response %s", body)
	}
	body, _ = request("POST", "/launch/wait", "")
	if !strings.Contains(body, noAndroidRemoteSession) {
		t.Fatalf("launch without session: %s", body)
	}
	body, _ = request("POST", "/stop/wait", "")
	if !strings.Contains(body, `"status":"OK"`) {
		t.Fatalf("stop without session: %s", body)
	}
	body, _ = request("GET", "/session/old%20phone", "")
	if !strings.Contains(body, "error.notfound.device") {
		t.Fatalf("lookup with old number: %s", body)
	}
}

func TestLegacyAndroidConsolePluginRoutes(t *testing.T) {
	database := legacyAndroidFixture(t, "it_legacy_android_console_plugins",
		"testdata/liquibase/plugin.changelog.xml",
		"testdata/liquibase/deviceremote.changelog.xml",
		"testdata/liquibase/devicereset.changelog.xml",
		"testdata/liquibase/deviceinfo.changelog.xml")
	execLegacyFixture(t, database, `
		CREATE TABLE userroles (id int PRIMARY KEY, superadmin bool NOT NULL);
		CREATE TABLE users (id int PRIMARY KEY, login text, email text, customerid int,
			userroleid int, authtoken text, passwordreset bool);
		CREATE TABLE permissions (id int PRIMARY KEY, name text);
		CREATE TABLE userrolepermissions (roleid int, permissionid int);
		INSERT INTO userroles VALUES (1, false), (2, false), (3, true);
		INSERT INTO users VALUES (1,'operator','op@example.test',2,1,'op-token',false),
			(2,'viewer',NULL,2,2,'viewer-token',false), (3,'reset',NULL,2,1,'reset-token',true),
			(4,'admin',NULL,2,3,'admin-token',false), (5,'other',NULL,3,3,'other-token',false);
		INSERT INTO permissions VALUES (1,'plugin_deviceremote_access'), (2,'plugin_devicereset_access');
		INSERT INTO userrolepermissions VALUES (1,1), (1,2);
		INSERT INTO plugins (identifier, name, description) VALUES
			('deviceremote','Remote','Remote'), ('devicereset','Reset','Reset'), ('deviceinfo','Info','Info');
		INSERT INTO plugin_devicereset_status (customerid, deviceid, factoryreset, reboot, lock, lockmessage)
		VALUES (2, 10, true, true, true, 'locked');
		INSERT INTO plugin_deviceremote_settings (customerid, serverurl, serversecret)
		VALUES (3, 'https://other.example.test/', 'other-secret');
	`)
	const secret = "test-console-secret"
	remote := LegacyAndroidConsolePlugin(secret, "deviceremote", "plugin_deviceremote_access")
	reset := LegacyAndroidConsolePlugin(secret, "devicereset", "plugin_devicereset_access")
	info := LegacyAndroidConsolePlugin(secret, "deviceinfo", "")
	router := gin.New()
	router.GET("/settings", remote(LegacyAndroidRemoteSettings))
	router.PUT("/settings", remote(LegacyAndroidSaveRemoteSettings))
	router.GET("/remote/:deviceId", remote(LegacyAndroidRemoteStatus))
	router.GET("/reset/:deviceId", reset(LegacyAndroidResetStatus))
	router.GET("/info", info(LegacyAndroidConsoleDeviceInfoSettings))

	check := func(method, path, login, token, body string, wantCode int, want string) {
		t.Helper()
		headers := map[string]string{}
		if login != "" {
			jwt, err := auth.MintConsoleJWT(secret, login, token, false)
			if err != nil {
				t.Fatal(err)
			}
			headers["Authorization"] = "Bearer " + jwt
		}
		response := serveLegacyFixture(router, method, path, body, headers)
		if response.Code != wantCode || !strings.Contains(response.Body.String(), want) {
			t.Fatalf("%s %s as %s: got %d %s, want %d with %q", method, path, login, response.Code, response.Body, wantCode, want)
		}
	}
	check("GET", "/settings", "", "", "", 403, "")
	check("GET", "/settings", "operator", "stale-token", "", 403, "")
	check("GET", "/settings", "reset", "reset-token", "", 403, "")
	check("GET", "/settings", "viewer", "viewer-token", "", 200, "error.permission.denied")
	check("GET", "/settings", "op@example.test", "op-token", "", 200, `"serverUrl":""`)
	check("PUT", "/settings", "operator", "op-token", `{"serverUrl":"  "}`, 200, "Remote server URL is required")
	check("PUT", "/settings", "operator", "op-token", `{"customerId":3,"serverUrl":" https://remote.example.test ","serverSecret":" one "}`, 200, `"status":"OK"`)
	check("PUT", "/settings", "operator", "op-token", `{"serverUrl":"https://remote.example.test/","serverSecret":" two "}`, 200, `"status":"OK"`)
	check("GET", "/settings", "admin", "admin-token", "", 200, `"serverUrl":"https://remote.example.test/","serverSecret":"two"`)
	check("GET", "/settings", "other", "other-token", "", 200, `"serverSecret":"other-secret"`)
	check("GET", "/remote/10", "operator", "op-token", "", 200, `"status":"idle"`)
	check("GET", "/remote/20", "operator", "op-token", "", 200, "error.notfound.device")
	check("GET", "/reset/10", "operator", "op-token", "", 200, `"factoryReset":true,"reboot":true,"lock":true,"lockMessage":"locked"`)
	check("GET", "/reset/30", "operator", "op-token", "", 200, `"data":null`)
	check("GET", "/info", "viewer", "viewer-token", "", 200, `"id":null,"dataPreservePeriod":30,"intervalMins":15,"sendData":false`)
	execLegacyFixture(t, database, `
		INSERT INTO plugin_deviceinfo_settings (customerid, datapreserveperiod, intervalmins, senddata) VALUES (2, 14, 5, true);
		INSERT INTO pluginsdisabled (pluginid, customerid) SELECT id, 2 FROM plugins WHERE identifier = 'deviceremote';
	`)
	check("GET", "/info", "viewer", "viewer-token", "", 200, `"dataPreservePeriod":14,"intervalMins":5,"sendData":true`)
	check("GET", "/settings", "admin", "admin-token", "", 404, "")
	check("GET", "/settings", "other", "other-token", "", 200, `"serverSecret":"other-secret"`)
}

func TestLegacyPublicLogo(t *testing.T) {
	const path = "/rest/public/logo"
	file := filepath.Join(t.TempDir(), "brand.png")
	const png = "\x89PNG\r\n\x1a\nfixture"
	if err := os.WriteFile(file, []byte(png), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		filename string
		status   int
		location string
		body     string
	}{
		{"", 307, "../images/logo.png", ""},
		{file, 200, "", png},
		{file + ".missing", 404, "", ""},
	} {
		router := gin.New()
		router.GET(path, LegacyPublicLogo(tc.filename))
		response := serveLegacyFixture(router, http.MethodGet, path, "", nil)
		if response.Code != tc.status || response.Header().Get("Location") != tc.location || response.Body.String() != tc.body {
			t.Fatalf("unexpected response %d %q, headers %v", response.Code, response.Body, response.Header())
		}
		if tc.status == 200 && (response.Header().Get("Content-Type") != "image/png" || response.Header().Get("Cache-Control") != "no-cache") {
			t.Fatalf("unexpected logo headers %v", response.Header())
		}
	}
}
