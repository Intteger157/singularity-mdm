package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/auth"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/handlers"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/testsupport"
)

const catalogSecret = "legacy-console-catalog-test"

var catalogRoutes = []struct{ method, path string }{
	{"GET", "/rest/private/applications/10"},
	{"GET", "/rest/private/applications/10/versions"},
	{"GET", "/rest/private/applications/admin/search"},
	{"GET", "/rest/private/applications/admin/search/local"},
	{"POST", "/rest/private/applications/autocomplete"},
	{"GET", "/rest/private/applications/configurations/10"},
	{"GET", "/rest/private/applications/search"},
	{"GET", "/rest/private/applications/search/local"},
	{"GET", "/rest/private/applications/version/101/configurations"},
	{"GET", "/rest/private/configurations/applications"},
	{"GET", "/rest/private/configurations/applications/11"},
	{"GET", "/rest/private/customers/prefix/second/used"},
	{"POST", "/rest/private/hints/disable"},
	{"POST", "/rest/private/hints/enable"},
	{"GET", "/rest/private/hints/history"},
	{"POST", "/rest/private/hints/history"},
	{"GET", "/rest/private/settings/userRole/2"},
	{"GET", "/rest/private/users/roles"},
	{"GET", "/rest/private/roles/all"},
	{"GET", "/rest/private/roles/permissions"},
}

func catalogRequest(t *testing.T, router http.Handler, method, path, body, login, ip string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.RemoteAddr = ip + ":12345"
	request.Header.Set("Content-Type", "text/plain")
	if login != "" {
		token, err := auth.MintConsoleJWT(catalogSecret, login, login+"-token", false)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func TestLegacyConsoleCatalogRoutesOptIn(t *testing.T) {
	t.Setenv("GO_LEGACY_CONSOLE_CATALOG_ENABLED", "false")
	t.Setenv("GO_LEGACY_CONSOLE_LOOKUPS_ENABLED", "true")
	t.Setenv("GO_LEGACY_CONSOLE_ALLOWED_IPS", "192.0.2.2")
	t.Setenv("GO_LEGACY_TRUSTED_PROXIES", "")
	disabled := newTestRouter(t)
	t.Setenv("GO_LEGACY_CONSOLE_CATALOG_ENABLED", "true")
	enabled := gin.New()
	registerRoutes(enabled, handlers.NewWindowsHandler(), catalogSecret, nil)
	for _, route := range catalogRoutes {
		for _, test := range []struct {
			router *gin.Engine
			login  string
			ip     string
			status int
		}{
			{disabled, "operator", "192.0.2.2", http.StatusNotFound},
			{enabled, "", "192.0.2.2", http.StatusForbidden},
			{enabled, "operator", "192.0.2.3", http.StatusForbidden},
			{enabled, "operator", "192.0.2.2", http.StatusServiceUnavailable},
		} {
			response := catalogRequest(t, test.router, route.method, route.path, "", test.login, test.ip)
			if response.Code != test.status {
				t.Errorf("%s %s: got %d %s, want %d", route.method, route.path, response.Code, response.Body, test.status)
			}
		}
	}
}

func TestLegacyConsoleCatalogPostgres(t *testing.T) {
	database := testsupport.OpenSchema(t, "it_legacy_console_catalog")
	previous := db.DB
	db.DB = database
	t.Cleanup(func() { db.DB = previous })
	if err := database.Exec(`
		CREATE TABLE customers (id int PRIMARY KEY, name text, master bool NOT NULL, prefix text);
		CREATE TABLE userroles (id int PRIMARY KEY, name text, superadmin bool NOT NULL);
		CREATE TABLE permissions (id int PRIMARY KEY, name text, superadmin bool NOT NULL);
		CREATE TABLE userrolepermissions (roleid int, permissionid int, PRIMARY KEY (roleid, permissionid));
		CREATE TABLE users (id int PRIMARY KEY, login text, email text, customerid int, userroleid int,
			authtoken text, passwordreset bool, allconfigavailable bool);
		CREATE TABLE userconfigurationaccess (userid int, configurationid int);
		CREATE TABLE configurations (id int PRIMARY KEY, name text, customerid int);
		CREATE TABLE applications (id int PRIMARY KEY, name text, pkg text, customerid int, latestversion int,
			runafterinstall bool, runatboot bool, type text, icontext text, iconid int,
			system bool, intent text, showicon bool, usekiosk bool);
		CREATE TABLE applicationversions (id int PRIMARY KEY, applicationid int, version text, versioncode int, url text,
			split bool, urlarmeabi text, urlarm64 text, apkhash text);
		CREATE TABLE configurationapplications (id int PRIMARY KEY, configurationid int, applicationid int, applicationversionid int,
			showicon bool, screenorder int, keycode int, bottom bool, longtap bool, remove bool, action int);
		CREATE TABLE configurationapplicationparameters (configurationid int, applicationid int, skipversioncheck bool);
		CREATE TABLE userrolesettings (id int PRIMARY KEY, customerid int, roleid int,
			columndisplayeddevicestatus bool, columndisplayeddeviceimei bool);
		CREATE TABLE userhints (id serial PRIMARY KEY, userid int NOT NULL REFERENCES users(id), hintkey varchar(100) NOT NULL,
			UNIQUE (userid, hintkey));
		CREATE TABLE userhinttypes (hintkey varchar(100) NOT NULL UNIQUE);
		CREATE FUNCTION mdm_app_version_comparison_index(text) RETURNS text LANGUAGE SQL IMMUTABLE AS
			'SELECT string_agg(lpad(regexp_replace(part, ''[^0-9]+'', '''', ''g''), 10, ''0''), '''' ORDER BY ord)
			FROM unnest(string_to_array($1, ''.'')) WITH ORDINALITY AS parts(part, ord)';

		INSERT INTO customers VALUES (1, 'Default', true, 'default'), (2, 'Local Org', false, 'Second'), (3, 'Other Org', false, 'Third');
		INSERT INTO userroles VALUES (1, 'Super Admin', true), (2, 'Org Admin', false), (3, 'Operator', false), (4, 'Viewer', false);
		INSERT INTO permissions VALUES (1, 'applications', false), (2, 'configurations', false), (3, 'global', true);
		INSERT INTO userrolepermissions VALUES (3, 1), (3, 2), (1, 3);
		INSERT INTO users VALUES
			(1, 'operator', 'op@example.test', 2, 3, 'operator-token', false, false),
			(2, 'viewer', NULL, 2, 4, 'viewer-token', false, true),
			(3, 'admin', NULL, 1, 1, 'admin-token', false, true),
			(4, 'orgadmin', NULL, 1, 2, 'orgadmin-token', false, true);
		INSERT INTO configurations VALUES (11, 'local config', 2), (12, 'Private config', 2), (13, 'Other config', 3);
		INSERT INTO userconfigurationaccess VALUES (1, 11), (1, 13);
		INSERT INTO applications
			(id, name, pkg, customerid, latestversion, type, showicon, usekiosk, system) VALUES
			(10, 'Local app', 'com.example.local', 2, 101, 'app', true, true, false),
			(20, 'Hidden app', 'com.example.hidden', 3, 201, 'app', true, false, false),
			(30, 'Shadowed common', 'com.example.local', 1, 301, 'app', true, false, false),
			(40, 'Shared web', 'https://example.test', 1, 401, 'web', false, false, false);
		INSERT INTO applicationversions VALUES
			(100, 10, '1.2', 102, 'https://example.test/old.apk', false, NULL, NULL, 'old-hash'),
			(101, 10, '1.10', 110, NULL, true, 'https://example.test/arm.apk', 'https://example.test/arm64.apk', 'new-hash'),
			(201, 20, '1.0', 100, NULL, false, NULL, NULL, NULL),
			(301, 30, '1.10', 110, NULL, false, NULL, NULL, NULL),
			(401, 40, '1.0', 100, 'https://example.test', false, NULL, NULL, NULL);
		INSERT INTO configurationapplications VALUES
			(1, 11, 10, 100, false, 4, 7, true, true, false, 1),
			(2, 13, 10, 101, true, 6, 8, false, false, false, 1);
		INSERT INTO configurationapplicationparameters VALUES (11, 10, true);
		INSERT INTO userrolesettings VALUES (1, 2, 2, false, true), (2, 3, 2, true, false);
		INSERT INTO userhinttypes VALUES ('hint.step.1'), ('hint.step.2');
		INSERT INTO userhints (userid, hintkey) VALUES (2, 'viewer-only');
	`).Error; err != nil {
		t.Fatal(err)
	}

	t.Setenv("GO_LEGACY_CONSOLE_CATALOG_ENABLED", "true")
	t.Setenv("GO_LEGACY_ORG_ADMIN_ROLE_ID", "2")
	t.Setenv("GO_LEGACY_CONSOLE_ALLOWED_IPS", "")
	router := gin.New()
	registerRoutes(router, handlers.NewWindowsHandler(), catalogSecret, nil)

	type row = map[string]any
	request := func(method, path, body, login, wantMessage string) any {
		t.Helper()
		response := catalogRequest(t, router, method, "/rest/private"+path, body, login, "192.0.2.2")
		var result struct {
			Status  string
			Message string
			Data    any
		}
		wantStatus := "OK"
		if wantMessage != "" {
			wantStatus = "ERROR"
		}
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil ||
			result.Status != wantStatus || result.Message != wantMessage ||
			(wantMessage == "" && response.Header().Get("Cache-Control") != "no-store") {
			t.Fatalf("%s %s as %s: %d %s, want %s %s", method, path, login, response.Code, response.Body, wantStatus, wantMessage)
		}
		return result.Data
	}
	get := func(path, login string) any {
		t.Helper()
		return request("GET", path, "", login, "")
	}
	rows := func(path, login string, wantCount int) []any {
		t.Helper()
		values, ok := get(path, login).([]any)
		if !ok || len(values) != wantCount {
			t.Fatalf("%s as %s: got %#v, want %d rows", path, login, values, wantCount)
		}
		return values
	}
	check := func(value any, want row) {
		t.Helper()
		actual, ok := value.(row)
		if !ok {
			t.Fatalf("got %#v, want object matching %#v", value, want)
		}
		for key, expected := range want {
			if found, ok := actual[key]; !ok || !reflect.DeepEqual(found, expected) {
				t.Errorf("%s: got %#v, want %#v in %#v", key, found, expected, actual)
			}
		}
	}
	request("GET", "/applications/search", "", "viewer", "error.permission.denied")
	request("GET", "/applications/admin/search", "", "operator", "error.permission.denied")
	check(rows("/applications/search", "operator", 2)[1], row{"id": float64(40), "common": true, "type": "web"})
	check(rows("/applications/search/LOCAL", "operator", 1)[0], row{"id": float64(10), "version": "1.10", "split": true})
	check(get("/applications/10", "operator"), row{"id": float64(10), "url": nil, "urlArm64": "https://example.test/arm64.apk",
		"latestVersion": float64(101), "usedVersionId": float64(101), "versionCode": float64(110), "configurations": []any{}})
	if get("/applications/20", "operator") != nil {
		t.Fatal("foreign application visible to operator")
	}
	rows("/applications/admin/search", "admin", 4)
	check(rows("/applications/admin/search/Hidden", "admin", 1)[0], row{"id": float64(20), "customerName": "Other Org"})
	autocomplete := request("POST", "/applications/autocomplete", " example.local ", "viewer", "")
	if !reflect.DeepEqual(autocomplete, []any{row{"id": float64(10), "name": "com.example.local"}, row{"id": float64(30), "name": "com.example.local"}}) {
		t.Fatalf("unexpected autocomplete: %#v", autocomplete)
	}
	versions := rows("/applications/10/versions", "operator", 2)
	check(versions[0], row{"version": "1.10", "apkHash": "new-hash", "versionCode": float64(110)})
	check(versions[1], row{"version": "1.2", "deletionProhibited": true})
	check(rows("/applications/40/versions", "operator", 1)[0], row{"deletionProhibited": true})
	request("GET", "/applications/20/versions", "", "operator", "error.internal.server")

	rows("/configurations/applications", "viewer", 2)
	candidates := rows("/configurations/applications/11", "operator", 3)
	for _, candidate := range candidates {
		if candidate.(row)["version"] == "1.2" {
			check(candidate, row{"id": float64(10), "usedVersionId": float64(100), "skipVersion": true,
				"selected": true, "outdated": true, "action": float64(1), "screenOrder": float64(4), "showIcon": false})
		}
	}
	request("GET", "/configurations/applications/12", "", "operator", "error.permission.denied")
	request("GET", "/configurations/applications/13", "", "operator", "error.permission.denied")
	check(rows("/applications/configurations/10", "operator", 1)[0], row{"configurationId": float64(11),
		"currentVersionText": "1.2", "latestVersionText": "1.10", "outdated": true, "useKiosk": true})
	check(rows("/applications/version/101/configurations", "operator", 1)[0], row{"configurationId": float64(11),
		"versionText": float64(101), "id": nil, "screenOrder": float64(4), "showIcon": false, "action": float64(1)})
	request("GET", "/applications/configurations/20", "", "operator", "error.permission.denied")
	request("GET", "/applications/version/201/configurations", "", "operator", "error.internal.server")

	if get("/customers/prefix/second/used", "operator") != true || get("/customers/prefix/missing/used", "operator") != false {
		t.Fatal("customer prefix lookup did not match case insensitively")
	}
	check(rows("/users/roles", "viewer", 3)[1], row{"id": float64(3), "superAdmin": false,
		"permissions": []any{row{"id": float64(1), "name": "applications", "description": nil, "superAdmin": false},
			row{"id": float64(2), "name": "configurations", "description": nil, "superAdmin": false}}})
	check(rows("/users/roles", "admin", 4)[0], row{"id": float64(1), "superAdmin": true})
	check(rows("/roles/all", "admin", 2)[0], row{"id": float64(3)})
	check(rows("/roles/permissions", "admin", 2)[0], row{"name": "applications", "superAdmin": false})
	request("GET", "/roles/all", "", "orgadmin", "error.permission.denied")
	request("GET", "/roles/permissions", "", "operator", "error.permission.denied")
	check(get("/settings/userRole/2", "operator"), row{"id": float64(1), "roleId": float64(2), "customerId": float64(2),
		"columnDisplayedDeviceStatus": false, "columnDisplayedDeviceImei": true, "columnDisplayedDeviceDate": true})
	check(get("/settings/userRole/4", "operator"), row{"id": nil, "roleId": float64(4), "customerId": float64(0),
		"columnDisplayedDeviceStatus": true, "columnDisplayedDeviceModel": nil})
	check(get("/settings/userRole/2", "admin"), row{"id": nil, "roleId": float64(2), "customerId": float64(0)})

	rows("/hints/history", "operator", 0)
	request("POST", "/hints/history", "hint.step.1", "operator", "")
	request("POST", "/hints/history", "hint.step.1", "operator", "")
	if !reflect.DeepEqual(get("/hints/history", "operator"), []any{"hint.step.1"}) {
		t.Fatal("marking a hint must be idempotent")
	}
	request("POST", "/hints/disable", "", "operator", "")
	if !reflect.DeepEqual(get("/hints/history", "operator"), []any{"hint.step.1", "hint.step.2"}) {
		t.Fatal("disabling hints must record all hint types")
	}
	request("POST", "/hints/enable", "", "operator", "")
	rows("/hints/history", "operator", 0)
	if !reflect.DeepEqual(get("/hints/history", "viewer"), []any{"viewer-only"}) {
		t.Fatal("changing hints affected another user")
	}

	if err := database.Exec("DELETE FROM customers WHERE id > 1").Error; err != nil {
		t.Fatal(err)
	}
	rows("/roles/all", "orgadmin", 2)
	rows("/roles/permissions", "orgadmin", 2)
}
