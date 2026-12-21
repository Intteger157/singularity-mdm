package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/auth"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/handlers"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/testsupport"
	"gorm.io/gorm"
)

func TestLegacyTransitionRoutesOptIn(t *testing.T) {
	t.Setenv("GO_LEGACY_TRANSITION_ENABLED", "false")
	t.Setenv("GO_LEGACY_CONSOLE_ADMIN_ENABLED", "true")
	t.Setenv("GO_LEGACY_CONSOLE_CATALOG_ENABLED", "true")
	t.Setenv("GO_LEGACY_CONSOLE_LOOKUPS_ENABLED", "true")
	t.Setenv("GO_CONSOLE_LOGIN_ENABLED", "true")
	t.Setenv("GO_ANDROID_CONSOLE_PLUGINS_ENABLED", "true")
	t.Setenv("GO_LEGACY_CONSOLE_ALLOWED_IPS", "192.0.2.2")
	t.Setenv("GO_LEGACY_DEVICE_ALLOWED_IPS", "192.0.2.2")
	t.Setenv("GO_LEGACY_TRUSTED_PROXIES", "")
	t.Setenv("GO_ANDROID_MQTT_URL", "")
	disabled := newTestRouter(t)
	t.Setenv("GO_LEGACY_TRANSITION_ENABLED", "true")
	enabled := newTestRouter(t)
	for _, test := range []struct {
		method, path string
		public       bool
	}{
		{"PUT", "/rest/plugins/devicereset/private/lock", false},
		{"PUT", "/rest/plugins/devicereset/private/unlock", false},
		{"PUT", "/rest/plugins/devicereset/private/reboot", false},
		{"PUT", "/rest/plugins/devicereset/private/reset", false},
		{"PUT", "/rest/plugins/devicereset/private/password", false},
		{"PUT", "/rest/plugins/deviceremote/private/start", false},
		{"PUT", "/rest/plugins/deviceremote/private/stop", false},
		{"GET", "/rest/plugins/deviceinventory/private/scan/123", false},
		{"POST", "/rest/plugins/deviceinventory/private/scan", false},
		{"PUT", "/rest/plugins/deviceinfo/deviceinfo-plugin-settings/private", false},
		{"POST", "/rest/private/devices/123/applicationSettings/notify", false},
		{"PUT", "/rest/private/users", false},
		{"PUT", "/rest/private/users/details", false},
		{"DELETE", "/rest/private/users/other/123", false},
		{"PUT", "/rest/private/users/superadmin/password", false},
		{"PUT", "/rest/private/roles", false},
		{"DELETE", "/rest/private/roles/123", false},
		{"GET", "/rest/public/qr/123", true},
		{"GET", "/rest/public/qr/json/123", true},
		{"PUT", "/rest/public/stats", true},
		{"PUT", "/rest/private/devices", false},
		{"DELETE", "/rest/private/devices/123", false},
		{"POST", "/rest/private/devices/deleteBulk", false},
		{"POST", "/rest/private/devices/groupBulk", false},
		{"GET", "/rest/private/devices/number/123", false},
		{"POST", "/rest/private/devices/search", false},
		{"GET", "/rest/private/configurations/123", false},
		{"DELETE", "/rest/private/configurations/123", false},
		{"PUT", "/rest/private/configurations", false},
		{"PUT", "/rest/private/configurations/copy", false},
		{"PUT", "/rest/private/configurations/application/upgrade", false},
		{"GET", "/rest/plugins/devicelog/log/private/devices/123/collection", false},
		{"PUT", "/rest/plugins/devicelog/log/private/devices/123/collection", false},
		{"PUT", "/rest/plugins/devicelog/devicelog-plugin-settings/private/rule", false},
		{"DELETE", "/rest/plugins/devicelog/devicelog-plugin-settings/private/rule/123", false},
		{"POST", "/rest/private/push", false},
		{"POST", "/rest/plugins/push/private/send", false},
		{"POST", "/rest/plugins/messaging/private/send", false},
		{"POST", "/rest/private/web-ui-files/raw", false},
		{"GET", "/rest/private/web-ui-files/123", false},
		{"POST", "/rest/private/web-ui-files/update", false},
		{"POST", "/rest/private/web-ui-files/remove", false},
		{"POST", "/rest/private/web-ui-files/configurations", false},
		{"POST", "/rest/private/config-files", false},
		{"POST", "/rest/private/icon-files", false},
		{"PUT", "/rest/private/applications/web", false},
		{"POST", "/rest/private/applications/configurations", false},
		{"POST", "/rest/private/applications/version/configurations", false},
		{"DELETE", "/rest/private/applications/123", false},
		{"DELETE", "/rest/private/applications/versions/123", false},
		{"POST", "/rest/videos", false},
		{"GET", "/rest/videos/123", true},
	} {
		closed := catalogRequest(t, disabled, test.method, test.path, "", "", "192.0.2.2")
		if closed.Code != http.StatusNotFound {
			t.Errorf("%s %s disabled: got %d", test.method, test.path, closed.Code)
		}
		blocked := catalogRequest(t, enabled, test.method, test.path, "", "operator", "192.0.2.3")
		if blocked.Code != http.StatusForbidden {
			t.Errorf("%s %s disallowed IP: got %d", test.method, test.path, blocked.Code)
		}
		if !test.public {
			anonymous := catalogRequest(t, enabled, test.method, test.path, "", "", "192.0.2.2")
			if anonymous.Code != http.StatusForbidden {
				t.Errorf("%s %s missing JWT: got %d", test.method, test.path, anonymous.Code)
			}
		}
	}
}

func createLegacyTransitionFixture(t *testing.T, database *gorm.DB) {
	t.Helper()
	createLegacyConsoleAdminFixture(t, database)
	if err := database.Exec(`
		ALTER TABLE configurations
			ADD COLUMN description text,
			ADD COLUMN password text,
			ADD COLUMN backgroundcolor text,
			ADD COLUMN textcolor text,
			ADD COLUMN backgroundimageurl text,
			ADD COLUMN iconsize text,
			ADD COLUMN desktopheader text,
			ADD COLUMN desktopheadertemplate text,
			ADD COLUMN displaystatus boolean,
			ADD COLUMN requestupdates text,
			ADD COLUMN disablelocation boolean,
			ADD COLUMN apppermissions text,
			ADD COLUMN pushoptions text,
			ADD COLUMN keepalivetime integer,
			ADD COLUMN autobrightness boolean,
			ADD COLUMN brightness integer,
			ADD COLUMN managetimeout boolean,
			ADD COLUMN timeout integer,
			ADD COLUMN lockvolume boolean,
			ADD COLUMN managevolume boolean,
			ADD COLUMN volume integer,
			ADD COLUMN passwordmode text,
			ADD COLUMN orientation integer,
			ADD COLUMN rundefaultlauncher boolean,
			ADD COLUMN disablescreenshots boolean,
			ADD COLUMN autostartforeground boolean,
			ADD COLUMN usedefaultdesignsettings boolean,
			ADD COLUMN timezone text,
			ADD COLUMN allowedclasses text,
			ADD COLUMN newserverurl text,
			ADD COLUMN locksafesettings boolean,
			ADD COLUMN permissive boolean,
			ADD COLUMN kioskexit boolean,
			ADD COLUMN showwifi boolean,
			ADD COLUMN gps boolean,
			ADD COLUMN bluetooth boolean,
			ADD COLUMN wifi boolean,
			ADD COLUMN mobiledata boolean,
			ADD COLUMN usbstorage boolean,
			ADD COLUMN mainappid integer,
			ADD COLUMN contentappid integer,
			ADD COLUMN eventreceivingcomponent text,
			ADD COLUMN kioskmode boolean,
			ADD COLUMN wifissid text,
			ADD COLUMN wifipassword text,
			ADD COLUMN wifisecuritytype text,
			ADD COLUMN encryptdevice boolean,
			ADD COLUMN qrparameters text,
			ADD COLUMN adminextras text,
			ADD COLUMN mobileenrollment boolean,
			ADD COLUMN kioskhome boolean,
			ADD COLUMN kioskrecents boolean,
			ADD COLUMN kiosknotifications boolean,
			ADD COLUMN kiosksysteminfo boolean,
			ADD COLUMN kioskkeyguard boolean,
			ADD COLUMN kiosklockbuttons boolean,
			ADD COLUMN kioskscreenon boolean,
			ADD COLUMN launcherurl text,
			ADD COLUMN restrictions text,
			ADD COLUMN autoupdate boolean,
			ADD COLUMN blockstatusbar boolean,
			ADD COLUMN systemupdatetype integer,
			ADD COLUMN systemupdatefrom text,
			ADD COLUMN systemupdateto text,
			ADD COLUMN scheduleappupdate boolean,
			ADD COLUMN appupdatefrom text,
			ADD COLUMN appupdateto text,
			ADD COLUMN downloadupdates text,
			ADD COLUMN defaultfilepath text,
			ADD COLUMN type integer DEFAULT 0, ADD COLUMN qrcodekey text NOT NULL DEFAULT md5(random()::text);
		ALTER TABLE users ADD COLUMN passwordresettoken text, ADD COLUMN twofactorsecret text;
		ALTER TABLE devices ADD COLUMN enrolltime bigint, ADD COLUMN publicip text, ADD COLUMN custom1 text,
			ADD COLUMN custom2 text, ADD COLUMN custom3 text, ADD COLUMN fastsearch text;
		ALTER TABLE applications ADD COLUMN showicon bool, ADD COLUMN usekiosk bool, ADD COLUMN iconid integer,
			ADD COLUMN icontext text, ADD COLUMN intent text, ADD COLUMN runafterinstall bool, ADD COLUMN runatboot bool;
		ALTER TABLE applicationversions ADD COLUMN apkhash text;
		ALTER TABLE configurationapplications ADD COLUMN applicationid integer, ADD COLUMN showicon boolean,
			ADD COLUMN action integer DEFAULT 1, ADD COLUMN screenorder integer, ADD COLUMN keycode integer,
			ADD COLUMN bottom boolean DEFAULT false, ADD COLUMN longtap boolean DEFAULT false;
		ALTER TABLE configurationfiles ADD COLUMN lastupdate bigint, ADD COLUMN devicepath text, ADD COLUMN remove boolean DEFAULT false;
		ALTER TABLE users ALTER COLUMN id ADD GENERATED BY DEFAULT AS IDENTITY (START WITH 500);
		ALTER TABLE userroles ALTER COLUMN id ADD GENERATED BY DEFAULT AS IDENTITY (START WITH 500);
		ALTER TABLE devices ALTER COLUMN id ADD GENERATED BY DEFAULT AS IDENTITY (START WITH 500);
		ALTER TABLE configurations ALTER COLUMN id ADD GENERATED BY DEFAULT AS IDENTITY (START WITH 500);
		ALTER TABLE applications ALTER COLUMN id ADD GENERATED BY DEFAULT AS IDENTITY (START WITH 500);
		ALTER TABLE applicationversions ALTER COLUMN id ADD GENERATED BY DEFAULT AS IDENTITY (START WITH 500);
		ALTER TABLE configurationfiles ALTER COLUMN id ADD GENERATED BY DEFAULT AS IDENTITY (START WITH 500);
		ALTER TABLE configurationapplications ALTER COLUMN id ADD GENERATED BY DEFAULT AS IDENTITY (START WITH 500);
		ALTER TABLE uploadedfiles ALTER COLUMN id ADD GENERATED BY DEFAULT AS IDENTITY (START WITH 500);
		ALTER TABLE applicationversions ADD CONSTRAINT app_versions_app FOREIGN KEY (applicationid) REFERENCES applications(id) ON DELETE CASCADE;
		CREATE TABLE configurationapplicationparameters (id serial PRIMARY KEY, configurationid int, applicationid int,
			skipversioncheck bool, UNIQUE(configurationid, applicationid));
		CREATE TABLE configurationapplicationsettings (id serial PRIMARY KEY, extrefid int, applicationid int, name text,
			type text, value text, comment text, readonly bool, lastupdate bigint, variable bool);
		CREATE TABLE devicestatuses (deviceid int PRIMARY KEY, applicationsstatus text, configfilesstatus text);
		CREATE TABLE usagestats (id serial PRIMARY KEY, instanceid text, webversion text, community bool, devicestotal int,
			devicesonline int, cputotal int, cpuused int, ramtotal int, ramused int, scheme text, arch text, os text);
		CREATE FUNCTION mdm_app_version_comparison_index(text) RETURNS text LANGUAGE sql IMMUTABLE AS $fn$ SELECT $1 $fn$;
		CREATE FUNCTION mdm_config_app_upgrade(bigint, bigint) RETURNS int LANGUAGE sql AS $fn$
			UPDATE configurationapplications SET applicationversionid = (SELECT latestversion FROM applications WHERE id = $2)
			WHERE configurationid = $1 AND applicationid = $2 RETURNING 1 $fn$;
		`).Error; err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		"testdata/liquibase/notification.changelog.xml",
		"testdata/liquibase/devicereset.changelog.xml",
		"testdata/liquibase/deviceremote.changelog.xml",
	} {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var changelog struct {
			Changes []struct {
				SQL []string `xml:"sql"`
			} `xml:"changeSet"`
		}
		if err := xml.Unmarshal(body, &changelog); err != nil {
			t.Fatal(err)
		}
		for _, change := range changelog.Changes {
			for _, block := range change.SQL {
				for _, sql := range strings.Split(block, ";") {
					sql = strings.TrimSpace(sql)
					if strings.HasPrefix(sql, "CREATE TABLE ") || strings.HasPrefix(sql, "ALTER TABLE ") {
						if err := database.Exec(sql).Error; err != nil {
							t.Fatal(err)
						}
					}
				}
			}
		}
	}
	if err := database.Exec(`
		INSERT INTO plugins (id, identifier, name, disabled) VALUES (10,'devicereset','Reset',false), (11,'deviceremote','Remote',false);
		INSERT INTO plugin_deviceremote_settings (customerid, serverurl, serversecret) VALUES (2,'https://remote.test','test');
		INSERT INTO permissions(name) VALUES ('edit_devices'), ('configurations'), ('add_config'), ('copy_config'), ('edit_files'),
			('edit_applications'), ('edit_application_versions'), ('push_api'), ('plugin_push_send'), ('plugin_messaging_send'),
			('plugin_devicereset_access'), ('plugin_deviceremote_access');
		INSERT INTO userrolepermissions SELECT 3,id FROM permissions WHERE id NOT IN (SELECT permissionid FROM userrolepermissions WHERE roleid = 3);
		UPDATE configurations SET qrcodekey = 'qr-legacy', mainappid = 101, eventreceivingcomponent = '.Admin',
			iconsize = 'SMALL', desktopheader = 'NO_HEADER', requestupdates = 'DONOTTRACK', apppermissions = 'GRANTALL', downloadupdates = 'UNLIMITED'
			WHERE id = 11;
		UPDATE applicationversions SET url = 'https://mdm.test/project/files/tenant/app.apk' WHERE id = 101;
		UPDATE configurationapplications SET applicationid = 10 WHERE id = 1;
		INSERT INTO configurations (id,name,customerid) VALUES (15,'Unused',2);
		INSERT INTO userconfigurationaccess VALUES (2,15);
		INSERT INTO devices (id, customerid, configurationid, number) VALUES (43,2,11,'disposable-a'),(44,2,11,'disposable-b');
		INSERT INTO devicegroups VALUES (43,31),(44,31);
		INSERT INTO applications VALUES (30,'Remove','test.remove',2,301,'app',false),(31,'Version','test.version',2,311,'app',false);
		INSERT INTO applicationversions VALUES (301,30,'1.0',100,null,false,null,null,null),(311,31,'2.0',200,null,false,null,null,null),(312,31,'1.0',100,null,false,null,null,null);
		INSERT INTO userroles VALUES (5,'Custom role',false);
		INSERT INTO users (id,login,name,customerid,userroleid,authtoken) VALUES
			(5,'disposable','Remove me',2,4,'dispose-token'), (6,'reset-user','Reset me',3,4,'previous-token');
		`).Error; err != nil {
		t.Fatal(err)
	}
}

func legacyTransitionMultipart(t *testing.T, router http.Handler, endpoint, user, filename string, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	token, err := auth.MintConsoleJWT(catalogSecret, user, user+"-token", false)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, endpoint, &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set("Authorization", "Bearer "+token)
	request.RemoteAddr = "192.0.2.2:12345"
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func TestLegacyInstallAndUpgradePostgres(t *testing.T) {
	database := testsupport.OpenSchema(t, "it_legacy_install_and_upgrade")
	previous := db.DB
	db.DB = database
	t.Cleanup(func() { db.DB = previous })
	createLegacyTransitionFixture(t, database)
	if err := database.Exec(`
		INSERT INTO applicationversions (id, applicationid, version, versioncode, url, split)
		VALUES (1101,10,'2.0',200,'https://mdm.test/project/files/tenant/latest.apk',false);
		UPDATE applications SET latestversion = 1101 WHERE id = 10;
		UPDATE configurations SET mainappid = 101, contentappid = 101 WHERE id = 11;
	`).Error; err != nil {
		t.Fatal(err)
	}
	t.Setenv("GO_LEGACY_TRANSITION_ENABLED", "true")
	t.Setenv("GO_LEGACY_ORG_ADMIN_ROLE_ID", "3")
	t.Setenv("GO_LEGACY_CONSOLE_ALLOWED_IPS", "192.0.2.2")
	router := gin.New()
	registerRoutes(router, handlers.NewWindowsHandler(), catalogSecret, nil)

	assign := func(links string, wantOK bool) {
		t.Helper()
		response := catalogRequest(t, router, "POST", "/rest/private/applications/configurations",
			`{"applicationId":10,"configurations":`+links+`}`, "operator", "192.0.2.2")
		if ok := response.Code == http.StatusOK && strings.Contains(response.Body.String(), `"status":"OK"`); ok != wantOK {
			t.Fatalf("assignment returned %d %s", response.Code, response.Body)
		}
	}
	assertCount := func(query string, expected int) {
		t.Helper()
		var count int
		if err := database.Raw(query).Row().Scan(&count); err != nil || count != expected {
			t.Fatalf("count = %d, want %d (err: %v) for %s", count, expected, err, query)
		}
	}

	assign(`[{"id":1,"configurationId":11,"action":1,"showIcon":true}]`, true)
	assertCount("SELECT count(*) FROM configurationapplications WHERE id = 1 AND applicationversionid = 101", 1)

	assign(`[{"id":1,"configurationId":11,"action":1,"showIcon":true,"upgrade":true},
		{"configurationId":13,"action":1,"showIcon":true,"upgrade":true}]`, false)
	assertCount("SELECT count(*) FROM configurationapplications WHERE id = 1 AND applicationversionid = 101", 1)

	const selected = `[{"id":1,"configurationId":11,"action":1,"showIcon":false,"screenOrder":7,"upgrade":true},
		{"configurationId":15,"action":1,"showIcon":true,"upgrade":true}]`
	assign(selected, true)
	assign(selected, true)
	assertCount("SELECT count(*) FROM configurationapplications WHERE applicationid = 10 AND configurationid IN (11,15)", 2)
	assertCount("SELECT count(*) FROM configurationapplications WHERE applicationid = 10 AND configurationid IN (11,15) AND applicationversionid = 1101", 2)
	assertCount("SELECT count(*) FROM configurationapplications WHERE id = 1 AND NOT showicon AND screenorder = 7", 1)
	assertCount("SELECT count(*) FROM configurations WHERE id = 11 AND mainappid = 1101 AND contentappid = 1101", 1)
}

func TestLegacyTransitionPostgres(t *testing.T) {
	database := testsupport.OpenSchema(t, "it_legacy_transition")
	original := db.DB
	db.DB = database
	t.Cleanup(func() { db.DB = original })
	createLegacyTransitionFixture(t, database)
	directory := t.TempDir()
	if err := os.Mkdir(filepath.Join(directory, "tenant"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "tenant", "app.apk"), []byte("fixture apk"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GO_LEGACY_TRANSITION_ENABLED", "true")
	t.Setenv("GO_LEGACY_ORG_ADMIN_ROLE_ID", "3")
	t.Setenv("GO_LEGACY_CONSOLE_ALLOWED_IPS", "192.0.2.2")
	t.Setenv("GO_LEGACY_DEVICE_ALLOWED_IPS", "192.0.2.2")
	t.Setenv("GO_ANDROID_BASE_URL", "https://mdm.test/project")
	t.Setenv("GO_ANDROID_LEGACY_CONTEXT_PATH", "/project")
	t.Setenv("GO_LEGACY_FILE_WRITE_DIR", directory)
	t.Setenv("GO_ANDROID_FILES_DIR", directory)
	t.Setenv("GO_LEGACY_UPLOAD_TEMP_DIR", t.TempDir())
	t.Setenv("GO_LEGACY_VIDEO_DIR", t.TempDir())
	t.Setenv("GO_ANDROID_NOTIFICATION_POLLING_ENABLED", "true")
	t.Setenv("GO_ANDROID_MQTT_URL", os.Getenv("HMDM_TEST_MQTT_URL"))
	t.Setenv("GO_ANDROID_MQTT_USER", "")
	t.Setenv("GO_ANDROID_MQTT_PASSWORD", "")
	router := gin.New()
	registerRoutes(router, handlers.NewWindowsHandler(), catalogSecret, nil)

	check := func(response *httptest.ResponseRecorder, part string) {
		t.Helper()
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "\"status\":\"OK\"") || !strings.Contains(response.Body.String(), part) {
			t.Fatalf("got %d %s, expected OK containing %q", response.Code, response.Body, part)
		}
	}
	request := func(method, path, body, login string) *httptest.ResponseRecorder {
		t.Helper()
		return catalogRequest(t, router, method, path, body, login, "192.0.2.2")
	}
	readInt := func(query string, args ...any) int {
		t.Helper()
		var value int
		if err := database.Raw(query, args...).Row().Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	for _, item := range []struct{ method, path, body, user, part string }{
		{"PUT", "/rest/plugins/devicereset/private/lock", "{\"deviceId\":41,\"lockMessage\":\"fixture\"}", "operator", ""},
		{"PUT", "/rest/plugins/devicereset/private/unlock", "{\"deviceId\":41}", "operator", ""},
		{"PUT", "/rest/plugins/devicereset/private/reboot", "{\"deviceId\":41}", "operator", ""},
		{"PUT", "/rest/plugins/devicereset/private/reset", "{\"deviceId\":41}", "operator", ""},
		{"PUT", "/rest/plugins/devicereset/private/password", "{\"deviceId\":41,\"password\":\"fixture\"}", "operator", ""},
		{"PUT", "/rest/plugins/deviceremote/private/start", "{\"deviceId\":41}", "operator", "\"status\":\"pending\""},
		{"PUT", "/rest/plugins/deviceremote/private/stop", "{\"deviceId\":41}", "operator", "\"status\":\"stopped\""},
		{"GET", "/rest/plugins/deviceinventory/private/scan/terminal", "", "operator", ""},
		{"POST", "/rest/plugins/deviceinventory/private/scan", "{\"deviceNumber\":\"terminal\"}", "operator", ""},
		{"PUT", "/rest/plugins/deviceinfo/deviceinfo-plugin-settings/private", "{\"intervalMins\":7,\"dataPreservePeriod\":12,\"sendData\":true}", "operator", ""},
		{"POST", "/rest/private/devices/41/applicationSettings/notify", "{}", "operator", ""},
		{"PUT", "/rest/private/users", "{\"login\":\"new-user\",\"name\":\"New\",\"newPassword\":\"5f4dcc3b5aa765d61d8327deb882cf99\",\"userRole\":{\"id\":4},\"groups\":[{\"id\":31}],\"allDevicesAvailable\":false}", "operator", ""},
		{"PUT", "/rest/private/users/details", "{\"id\":2,\"name\":\"New Operator\",\"email\":\"new@example.test\"}", "operator", "New Operator"},
		{"DELETE", "/rest/private/users/other/5", "", "operator", ""},
		{"PUT", "/rest/private/users/superadmin/password", "{\"id\":6,\"newPassword\":\"5f4dcc3b5aa765d61d8327deb882cf99\"}", "admin", "success.operation.completed"},
		{"PUT", "/rest/private/roles", "{\"name\":\"Field role\",\"permissions\":[{\"id\":1}]}", "admin", ""},
		{"DELETE", "/rest/private/roles/5", "", "admin", ""},
		{"PUT", "/rest/public/stats", "{\"instanceId\":\"test-fixture\",\"devicesTotal\":3,\"devicesOnline\":1}", "", ""},
		{"PUT", "/rest/private/devices", "{\"number\":\"new-device\",\"configurationId\":11,\"groups\":[{\"id\":31}]}", "operator", ""},
		{"DELETE", "/rest/private/devices/43", "", "operator", ""},
		{"POST", "/rest/private/devices/deleteBulk", "{\"ids\":[44]}", "operator", ""},
		{"POST", "/rest/private/devices/groupBulk", "{\"ids\":[41],\"groups\":[{\"id\":32}],\"action\":\"set\"}", "operator", ""},
		{"GET", "/rest/private/devices/number/terminal", "", "operator", "terminal"},
		{"POST", "/rest/private/devices/search", "{\"pageNum\":1,\"pageSize\":10,\"value\":\"term\"}", "operator", "\"totalItemsCount\":1"},
		{"GET", "/rest/private/configurations/11", "", "operator", "Assigned"},
		{"DELETE", "/rest/private/configurations/15", "", "operator", ""},
		{"PUT", "/rest/private/configurations", "{\"name\":\"New configuration\",\"applications\":[{\"id\":10,\"usedVersionId\":101,\"action\":1,\"showIcon\":true}]}", "operator", "New configuration"},
		{"PUT", "/rest/private/configurations/copy", "{\"id\":11,\"name\":\"Copy configuration\"}", "operator", ""},
		{"PUT", "/rest/private/configurations/application/upgrade", "{\"configurationId\":11,\"applicationId\":10}", "operator", "Assigned"},
		{"PUT", "/rest/plugins/devicelog/devicelog-plugin-settings/private/rule", "{\"name\":\"Test rule\",\"applicationId\":10,\"severity\":\"INFO\",\"devices\":[{\"id\":41}]}", "operator", ""},
		{"DELETE", "/rest/plugins/devicelog/devicelog-plugin-settings/private/rule/1", "", "operator", ""},
		{"POST", "/rest/private/push", "{\"deviceNumbers\":[\"terminal\"],\"messageType\":\"test\"}", "operator", ""},
		{"POST", "/rest/plugins/push/private/send", "{\"scope\":\"device\",\"deviceNumber\":\"terminal\",\"messageType\":\"test2\",\"payload\":\"{\\\"test\\\":true}\"}", "operator", ""},
		{"POST", "/rest/plugins/messaging/private/send", "{\"scope\":\"device\",\"deviceNumber\":\"terminal\",\"message\":\"test\\\"\\\\message\"}", "operator", ""},
		{"PUT", "/rest/private/applications/web", "{\"name\":\"Docs\",\"url\":\"https://example.test/guide\"}", "operator", "Docs"},
		{"POST", "/rest/private/applications/configurations", "{\"applicationId\":10,\"configurations\":[{\"id\":1,\"applicationId\":10,\"configurationId\":11,\"action\":1,\"showIcon\":true,\"notify\":true}]}", "operator", ""},
		{"POST", "/rest/private/applications/version/configurations", "{\"applicationVersionId\":101,\"configurations\":[{\"applicationId\":10,\"configurationId\":11,\"action\":1,\"showIcon\":true,\"notify\":true}]}", "operator", ""},
		{"DELETE", "/rest/private/applications/30", "", "operator", ""},
		{"DELETE", "/rest/private/applications/versions/311", "", "operator", ""},
	} {
		response := request(item.method, item.path, item.body, item.user)
		if !strings.Contains(response.Body.String(), "\"status\":\"OK\"") || response.Code != http.StatusOK {
			t.Errorf("%s %s: %d %s", item.method, item.path, response.Code, response.Body)
			continue
		}
		check(response, item.part)
	}
	data := request("GET", "/rest/public/qr/json/qr-legacy?deviceId=unit%22test&create=1&group=A&group=B&useId=imei", "", "")
	if data.Code != http.StatusOK || !json.Valid(data.Body.Bytes()) || !strings.Contains(data.Body.String(), "Tenant Two") ||
		!strings.Contains(data.Body.String(), "\"com.hmdm.GROUP\":\"A,B\"") {
		t.Fatalf("QR extras: %d %s", data.Code, data.Body)
	}
	code := request("GET", "/rest/public/qr/qr-legacy?size=250", "", "")
	decoded, err := png.Decode(code.Body)
	if code.Code != http.StatusOK || code.Header().Get("Content-Type") != "image/png" || err != nil || decoded.Bounds().Dx() != 250 {
		t.Fatalf("QR PNG: %d, %v", code.Code, err)
	}
	if readInt("SELECT count(*) FROM applicationversions WHERE id = 101 AND apkhash IS NOT NULL") != 1 {
		t.Fatal("local APK checksum was not persisted")
	}
	raw := legacyTransitionMultipart(t, router, "/rest/private/web-ui-files/raw", "operator", "asset.txt", []byte("original"))
	check(raw, "serverPath")
	var staged struct{ Data struct{ ServerPath string } }
	if err := json.Unmarshal(raw.Body.Bytes(), &staged); err != nil {
		t.Fatal(err)
	}
	temp := request("GET", "/rest/private/web-ui-files/"+url.PathEscape(staged.Data.ServerPath), "", "operator")
	if temp.Code != http.StatusOK || temp.Body.String() != "original" {
		t.Fatalf("temporary download: %d %s", temp.Code, temp.Body)
	}
	if temp := request("GET", "/rest/private/web-ui-files/"+url.PathEscape(staged.Data.ServerPath), "", "outsider"); temp.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant temporary download: %d", temp.Code)
	}
	check(request("POST", "/rest/private/web-ui-files/update", fmt.Sprintf("{\"tmpPath\":%q,\"filePath\":\"asset.txt\",\"devicePath\":\"/sdcard/asset.txt\"}", staged.Data.ServerPath), "operator"), "asset.txt")
	assetID := readInt("SELECT id FROM uploadedfiles WHERE filepath = 'asset.txt' AND customerid = 2")
	check(request("POST", "/rest/private/web-ui-files/configurations", fmt.Sprintf("{\"fileId\":%d,\"configurations\":[{\"configurationId\":11,\"upload\":true,\"notify\":true}]}", assetID), "operator"), "")
	linkID := readInt("SELECT id FROM configurationfiles WHERE fileid = ? AND configurationid = 11", assetID)
	response := request("POST", "/rest/private/web-ui-files/remove", fmt.Sprintf("{\"id\":%d}", assetID), "operator")
	if !strings.Contains(response.Body.String(), "error.used.file") {
		t.Fatalf("linked file removal: %s", response.Body)
	}
	check(request("POST", "/rest/private/web-ui-files/configurations", fmt.Sprintf("{\"fileId\":%d,\"configurations\":[{\"id\":%d,\"configurationId\":11,\"upload\":false}]}", assetID, linkID), "operator"), "")
	check(request("POST", "/rest/private/web-ui-files/remove", fmt.Sprintf("{\"id\":%d}", assetID), "operator"), "")
	if _, err := os.Stat(filepath.Join(directory, "tenant", "asset.txt")); !os.IsNotExist(err) {
		t.Fatalf("removed file still present: %v", err)
	}
	check(legacyTransitionMultipart(t, router, "/rest/private/config-files", "operator", "setting.conf", []byte("mode=test")), "setting.conf")
	var icon bytes.Buffer
	if err := png.Encode(&icon, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	check(legacyTransitionMultipart(t, router, "/rest/private/icon-files", "operator", "icon.png", icon.Bytes()), ".png")
	check(legacyTransitionMultipart(t, router, "/rest/videos", "admin", "training.mp4", []byte("training payload")), "/rest/videos/training.mp4")
	video := request("GET", "/rest/videos/training.mp4", "", "")
	if video.Code != http.StatusOK || video.Body.String() != "training payload" {
		t.Fatalf("video download: %d %s", video.Code, video.Body)
	}
	crossTenant := request("PUT", "/rest/plugins/devicereset/private/reboot", "{\"deviceId\":42}", "operator")
	if !strings.Contains(crossTenant.Body.String(), "error.notfound.device") {
		t.Fatalf("cross-tenant device command: %s", crossTenant.Body)
	}
	if readInt("SELECT count(*) FROM pushmessages WHERE deviceid = 42") != 0 {
		t.Fatal("a command escaped tenant scope")
	}
	if readInt("SELECT count(*) FROM plugin_audit_log WHERE action = 'plugin.audit.action.password.reset' AND payload NOT LIKE '%fixture%'") != 1 {
		t.Fatal("device password audit is missing or recorded the password")
	}
	if readInt("SELECT count(*) FROM usagestats WHERE instanceid = 'test-fixture' AND devicesonline = 1") != 1 {
		t.Fatal("usage statistics were not saved")
	}
	if readInt("SELECT latestversion FROM applications WHERE id = 31") != 312 {
		t.Fatal("deleting an unused version did not recalculate latestversion")
	}
	change := request("PUT", "/rest/private/configurations", "{\"id\":11,\"name\":\"Invalid update\",\"files\":[{\"fileId\":52}]}", "operator")
	if !strings.Contains(change.Body.String(), "error.permission.denied") ||
		readInt("SELECT count(*) FROM configurations WHERE id = 11 AND name = 'Assigned'") != 1 ||
		readInt("SELECT count(*) FROM configurationapplications WHERE configurationid = 11 AND applicationversionid = 101") != 1 {
		t.Fatalf("cross-tenant configuration write did not roll back: %s", change.Body)
	}
	if readInt("SELECT count(*) FROM pendingpushes WHERE status = 0") < 12 {
		t.Fatal("Android state changes did not enqueue notifications")
	}
	poll := request("GET", "/rest/notifications/device/retired", "", "")
	check(poll, "inventoryScan")
	if readInt("SELECT count(*) FROM pendingpushes p JOIN pushmessages m ON p.messageid = m.id WHERE m.deviceid = 41 AND p.status = 0") != 0 {
		t.Fatal("polling did not claim queued commands")
	}
	legacyTransitionMQTT(t, request)

	t.Setenv("GO_MDM_STANDALONE", "true")
	if err := database.Exec(`CREATE TABLE hmdm_android_status_refresh (
		deviceid int PRIMARY KEY REFERENCES devices(id) ON DELETE CASCADE, next_attempt timestamptz NOT NULL DEFAULT now());
	`).Error; err != nil {
		t.Fatal(err)
	}
	pending := readInt("SELECT count(*) FROM pushmessages")
	settingsFileID := readInt("SELECT id FROM uploadedfiles WHERE filepath = 'setting.conf' AND customerid = 2")
	check(request("POST", "/rest/private/web-ui-files/configurations",
		fmt.Sprintf("{\"fileId\":%d,\"configurations\":[{\"configurationId\":11,\"upload\":true,\"notify\":false}]}", settingsFileID), "operator"), "")
	if readInt("SELECT count(*) FROM hmdm_android_status_refresh WHERE deviceid=41") != 1 ||
		readInt("SELECT count(*) FROM hmdm_android_status_refresh WHERE deviceid=42") != 0 ||
		readInt("SELECT count(*) FROM pushmessages") != pending {
		t.Fatal("changing file links must refresh the affected device status without a push")
	}
}

func legacyTransitionMQTT(t *testing.T, request func(string, string, string, string) *httptest.ResponseRecorder) {
	t.Helper()
	address := os.Getenv("HMDM_TEST_MQTT_URL")
	if address == "" {
		t.Log("MQTT verification skipped: HMDM_TEST_MQTT_URL is unset")
		return
	}
	client := mqtt.NewClient(mqtt.NewClientOptions().AddBroker(address).SetClientID("hmdm-transition-test").SetConnectTimeout(3 * time.Second))
	if token := client.Connect(); !token.WaitTimeout(4*time.Second) || token.Error() != nil {
		t.Fatalf("connect MQTT subscriber: %v", token.Error())
	}
	defer client.Disconnect(100)
	received := make(chan string, 1)
	if token := client.Subscribe("retired", 2, func(_ mqtt.Client, message mqtt.Message) {
		select {
		case received <- string(message.Payload()):
		default:
		}
	}); !token.WaitTimeout(3*time.Second) || token.Error() != nil {
		t.Fatalf("subscribe to old device number: %v", token.Error())
	}
	response := request("POST", "/rest/private/devices/41/applicationSettings/notify", "{}", "operator")
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "\"status\":\"OK\"") {
		t.Fatalf("MQTT-triggering request: %d %s", response.Code, response.Body)
	}
	select {
	case payload := <-received:
		if !strings.Contains(payload, "appConfigUpdated") {
			t.Fatalf("unexpected MQTT payload: %s", payload)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("launcher did not receive MQTT publication on its old number")
	}
}
