package handlers

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/auth"
)

func TestLegacyConsoleLookups(t *testing.T) {
	database := legacyAndroidFixture(t, "it_legacy_console_lookups")
	execLegacyFixture(t, database, `
		CREATE TABLE userroles (id int PRIMARY KEY, superadmin bool NOT NULL);
		CREATE TABLE users (id int PRIMARY KEY, login text, email text, customerid int, userroleid int,
			authtoken text, passwordreset bool, allconfigavailable bool, alldevicesavailable bool);
		CREATE TABLE permissions (id int PRIMARY KEY, name text);
		CREATE TABLE userrolepermissions (roleid int, permissionid int);
		CREATE TABLE userconfigurationaccess (userid int, configurationid int);
		CREATE TABLE userdevicegroupsaccess (userid int, groupid int);
		ALTER TABLE configurations ADD COLUMN name text, ADD COLUMN customerid int, ADD COLUMN description text,
			ADD COLUMN scheduleappupdate bool, ADD COLUMN gps bool, ADD COLUMN password text,
			ADD COLUMN wifissid text, ADD COLUMN downloadupdates text, ADD COLUMN autoupdate bool;
		ALTER TABLE groups ADD COLUMN name text, ADD COLUMN customerid int;
		ALTER TABLE devices ADD COLUMN imei text, ADD COLUMN infojson jsonb;
		CREATE TABLE uploadedfiles (id int PRIMARY KEY, customerid int, description text, external bool,
			filepath text, externalurl text);
		CREATE TABLE icons (id int PRIMARY KEY, customerid int, name text, fileid int);

		INSERT INTO userroles VALUES (1, false), (2, false), (3, true);
		INSERT INTO permissions VALUES (1, 'CONFIGURATIONS');
		INSERT INTO userrolepermissions VALUES (1, 1);
		INSERT INTO users VALUES
			(1, 'operator', 'op@example.test', 2, 1, 'current', false, false, false),
			(2, 'viewer', NULL, 2, 2, 'viewer', false, true, true),
			(3, 'admin', NULL, 2, 3, 'admin', false, true, true),
			(4, 'reset', NULL, 2, 3, 'reset', true, true, true);
		INSERT INTO configurations
			(id, name, customerid, description, gps, password, wifissid, downloadupdates, autoupdate) VALUES
			(11, 'Alpha', 2, 'Description for warehouse', false, 'config-password', 'warehouse-wifi', 'WIFI', true),
			(12, 'Private', 2, 'Warehouse', NULL, NULL, NULL, 'UNLIMITED', false),
			(13, 'Other tenant', 3, 'Warehouse', NULL, NULL, NULL, 'UNLIMITED', false);
		INSERT INTO userconfigurationaccess VALUES (1, 11), (1, 13);
		INSERT INTO groups VALUES (100, 'Allowed', 2), (101, 'Hidden', 2), (102, 'Other', 3);
		INSERT INTO userdevicegroupsaccess VALUES (1, 100), (1, 102);
		INSERT INTO devicegroups VALUES (10, 100), (20, 102), (30, 101);
		UPDATE devices SET imei = 'PHONE-123', info = 'legacy phone info' WHERE id = 10;
		INSERT INTO devices (id, number, customerid, imei, infojson) VALUES
			(40, 'matched-by-imei', 2, 'PHONE-456', NULL),
			(41, 'matched-by-info', 2, NULL, '{"imei":"PHONE-789"}');
		INSERT INTO devicegroups VALUES (40, 100), (41, 100);
		INSERT INTO devices (id, number, customerid)
			SELECT id, 'another-' || id, 2 FROM generate_series(50, 60) AS id;
		INSERT INTO uploadedfiles VALUES
			(1, 2, 'Display name', false, '/icon.png', NULL),
			(2, 2, '', true, '/ignored.png', 'https://example.test/remote.png'),
			(3, 3, 'Other tenant', false, '/other.png', NULL),
			(4, 2, NULL, false, '/local.png', NULL);
		INSERT INTO icons VALUES (1, 2, 'Alpha', 1), (2, 2, 'Remote', 2), (3, 3, 'Other', 3), (4, 2, 'Zeta', 4);
	`)

	const secret = "legacy-console-lookup-test"
	router := gin.New()
	lookup := LegacyConsoleLookup(secret, "")
	search := LegacyConsoleLookup(secret, "configurations")(LegacyConfigurationSearch("https://mdm.example.test"))
	router.GET("/configurations/search", search)
	router.GET("/configurations/search/:value", search)
	router.GET("/configurations/list", lookup(LegacyConfigurationNames))
	router.POST("/configurations/autocomplete", lookup(LegacyConfigurationNames))
	router.GET("/groups/search", lookup(LegacyGroupSearch))
	router.GET("/groups/search/:value", lookup(LegacyGroupSearch))
	router.POST("/groups/autocomplete", lookup(LegacyGroupAutocomplete))
	router.GET("/icons/search", lookup(LegacyIconSearch))
	router.GET("/icons/search/:value", lookup(LegacyIconSearch))
	router.POST("/devices/autocomplete", lookup(LegacyDeviceAutocomplete))

	request := func(method, path, body, login, token string, wantCode int) string {
		t.Helper()
		headers := map[string]string{"Content-Type": "text/plain"}
		if login != "" {
			jwt, err := auth.MintConsoleJWT(secret, login, token, false)
			if err != nil {
				t.Fatal(err)
			}
			headers["Authorization"] = "Bearer " + jwt
		}
		response := serveLegacyFixture(router, method, path, body, headers)
		if response.Code != wantCode {
			t.Fatalf("%s %s as %s: got %d %s, want %d", method, path, login, response.Code, response.Body, wantCode)
		}
		return response.Body.String()
	}
	request("GET", "/groups/search", "", "", "", http.StatusForbidden)
	request("GET", "/groups/search", "", "operator", "stale", http.StatusForbidden)
	request("GET", "/groups/search", "", "reset", "reset", http.StatusForbidden)
	if got := request("GET", "/configurations/search", "", "viewer", "viewer", 200); got !=
		`{"data":null,"message":"error.permission.denied","status":"ERROR"}` {
		t.Fatalf("configuration search without permission: %s", got)
	}

	type row = map[string]any
	readRows := func(method, path, filter, login, token string) []row {
		t.Helper()
		body := request(method, path, filter, login, token, 200)
		var result struct {
			Status string
			Data   []row
		}
		if err := json.Unmarshal([]byte(body), &result); err != nil || result.Status != "OK" || result.Data == nil {
			t.Fatalf("%s %s: %s (%v)", method, path, body, err)
		}
		return result.Data
	}
	check := func(rows []row, want []row) {
		t.Helper()
		if !reflect.DeepEqual(rows, want) {
			t.Fatalf("got %+v, want %+v", rows, want)
		}
	}

	configs := readRows("GET", "/configurations/search/WAREHOUSE", "", "op@example.test", "current")
	if len(configs) != 1 || configs[0]["id"] != float64(11) || configs[0]["gps"] != false ||
		configs[0]["scheduleAppUpdate"] != false || configs[0]["autoUpdate"] != false ||
		configs[0]["wifiSSID"] != "warehouse-wifi" || configs[0]["downloadUpdates"] != "WIFI" ||
		configs[0]["baseUrl"] != "https://mdm.example.test" || configs[0]["applicationSettings"] != nil ||
		!reflect.DeepEqual(configs[0]["applications"], []any{}) {
		t.Fatalf("unexpected configuration search results %+v", configs)
	}
	configs = readRows("GET", "/configurations/search", "", "admin", "admin")
	if len(configs) != 2 || configs[1]["name"] != "Private" || configs[1]["gps"] != nil {
		t.Fatalf("unexpected admin configuration search results %+v", configs)
	}
	check(readRows("GET", "/configurations/list", "", "viewer", "viewer"),
		[]row{{"id": float64(11), "name": "Alpha"}, {"id": float64(12), "name": "Private"}})
	check(readRows("POST", "/configurations/autocomplete", "for WAREHOUSE", "operator", "current"),
		[]row{{"id": float64(11), "name": "Alpha"}})
	check(readRows("GET", "/groups/search", "", "operator", "current"),
		[]row{{"id": float64(100), "name": "Allowed", "customerId": float64(2)}})
	check(readRows("GET", "/groups/search/HIDDEN", "", "operator", "current"), []row{})
	check(readRows("POST", "/groups/autocomplete", "", "operator", "current"),
		[]row{{"id": float64(100), "name": "Allowed"}})
	check(readRows("GET", "/icons/search", "", "operator", "current"), []row{
		{"id": float64(1), "name": "Alpha", "fileId": float64(1), "customerId": float64(2), "fileName": "Display name"},
		{"id": float64(2), "name": "Remote", "fileId": float64(2), "customerId": float64(2), "fileName": "https://example.test/remote.png"},
		{"id": float64(4), "name": "Zeta", "fileId": float64(4), "customerId": float64(2), "fileName": "/local.png"},
	})
	check(readRows("GET", "/icons/search/REMOTE", "", "operator", "current"), []row{
		{"id": float64(2), "name": "Remote", "fileId": float64(2), "customerId": float64(2), "fileName": "https://example.test/remote.png"},
	})
	check(readRows("POST", "/devices/autocomplete", " phone ", "operator", "current"), []row{
		{"id": float64(10), "name": "phone", "imei": "PHONE-123", "info": "legacy phone info"},
		{"id": float64(40), "name": "matched-by-imei", "imei": "PHONE-456", "info": nil},
		{"id": float64(41), "name": "matched-by-info", "imei": nil, "info": nil},
	})
	check(readRows("POST", "/devices/autocomplete", "other", "operator", "current"), []row{})
	check(readRows("POST", "/devices/autocomplete", "wait", "operator", "current"), []row{})
	if rows := readRows("POST", "/devices/autocomplete", "another-", "viewer", "viewer"); len(rows) != 10 {
		t.Fatalf("device autocomplete returned %d results, want 10", len(rows))
	}
}
