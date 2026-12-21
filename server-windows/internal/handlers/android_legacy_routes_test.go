package handlers

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/middleware"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/testsupport"
	"gorm.io/gorm"
)

const legacyTestSecret = "legacy-fixture"

func legacyFixtureSignature(path string) string {
	digest := sha1.Sum([]byte(legacyTestSecret + path))
	return strings.ToUpper(hex.EncodeToString(digest[:]))
}

func legacyAndroidFixture(t *testing.T, schema string, changelogs ...string) *gorm.DB {
	t.Helper()
	database := testsupport.OpenSchema(t, schema)
	previous := db.DB
	db.DB = database
	t.Cleanup(func() { db.DB = previous })
	execLegacyFixture(t, database, `
		CREATE TABLE customers (id int PRIMARY KEY, master bool NOT NULL DEFAULT false);
		CREATE TABLE applications (id int PRIMARY KEY, pkg text NOT NULL, customerid int NOT NULL REFERENCES customers(id));
		CREATE TABLE applicationversions (id int PRIMARY KEY, url text NOT NULL);
		CREATE TABLE configurations (id int PRIMARY KEY, mainappid int REFERENCES applicationversions(id));
		CREATE TABLE groups (id int PRIMARY KEY);
		CREATE TABLE devices (id int PRIMARY KEY, number text NOT NULL UNIQUE, oldnumber text,
			customerid int NOT NULL REFERENCES customers(id), configurationid int, info text, imeiupdatets bigint);
		CREATE TABLE devicegroups (deviceid int REFERENCES devices(id), groupid int REFERENCES groups(id));
		INSERT INTO customers (id, master) VALUES (1, true), (2, false), (3, false);
		INSERT INTO devices (id, number, oldnumber, customerid, configurationid) VALUES
			(10, 'phone', 'old phone', 2, 11), (20, 'other', NULL, 3, 12), (30, 'wait', NULL, 2, 11);
	`)
	for _, changelog := range changelogs {
		data, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(changelog)))
		if err != nil {
			t.Fatal(err)
		}
		var parsed struct {
			Changes []struct {
				SQL []string `xml:"sql"`
			} `xml:"changeSet"`
		}
		if err := xml.Unmarshal(data, &parsed); err != nil {
			t.Fatal(err)
		}
		for _, change := range parsed.Changes {
			for _, sql := range change.SQL {
				if sql = strings.TrimSpace(sql); strings.HasPrefix(sql, "CREATE TABLE") || strings.HasPrefix(sql, "ALTER TABLE") {
					execLegacyFixture(t, database, sql)
				}
			}
		}
	}
	return database
}

func execLegacyFixture(t *testing.T, database *gorm.DB, sql string) {
	t.Helper()
	if err := database.Exec(sql).Error; err != nil {
		t.Fatal(err)
	}
}

func serveLegacyFixture(router http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	return response
}

func testLegacyJSON(t *testing.T, response *httptest.ResponseRecorder, want string) {
	t.Helper()
	if response.Code != http.StatusOK || response.Body.String() != want {
		t.Fatalf("got %d %s, want 200 %s", response.Code, response.Body.String(), want)
	}
}

func TestAndroidLegacyLongPoll(t *testing.T) {
	database := legacyAndroidFixture(t, "it_android_legacy_long_poll",
		"testdata/liquibase/notification.changelog.xml")
	queue := func(deviceID, messageID int) {
		t.Helper()
		if err := database.Exec(`WITH queued AS (
			INSERT INTO pushmessages (id, messagetype, deviceid) VALUES (?, 'configUpdated', ?) RETURNING id
		) INSERT INTO pendingpushes (messageid, createtime) SELECT id, 101 FROM queued`, messageID, deviceID).Error; err != nil {
			t.Fatal(err)
		}
	}

	router := gin.New()
	router.GET(androidLongPollPath+"*number", AndroidLongPoll(1500*time.Millisecond, legacyTestSecret, true, "/legacy"))
	request := func(number string) *httptest.ResponseRecorder {
		path := androidLongPollPath + number
		return serveLegacyFixture(router, "GET", path+"?ignored=true", "", map[string]string{
			"X-Request-Signature": legacyFixtureSignature("/legacy" + strings.ReplaceAll(path, "%20", " ")),
		})
	}
	queue(10, 1)
	if response := serveLegacyFixture(router, "GET", androidLongPollPath+"phone", "", nil); response.Code != http.StatusForbidden {
		t.Fatalf("unsigned poll returned %d", response.Code)
	}
	if response := request("old%20phone"); response.Code != http.StatusNotFound {
		t.Fatalf("old number returned %d", response.Code)
	}
	const command = `{"data":[{"messageType":"configUpdated","payload":null}],"message":null,"status":"OK"}` + "\n"

	errWriter := &legacyPollFailedFlush{ResponseRecorder: httptest.NewRecorder()}
	req := httptest.NewRequest("GET", androidLongPollPath+"phone", nil)
	req.Header.Set("X-Request-Signature", legacyFixtureSignature("/legacy"+androidLongPollPath+"phone"))
	router.ServeHTTP(errWriter, req)
	var status int
	if err := database.Raw("SELECT status FROM pendingpushes WHERE messageid = 1").Scan(&status).Error; err != nil || status != 0 {
		t.Fatalf("flush failure must leave the message pending, status %d error %v", status, err)
	}
	testLegacyJSON(t, request("phone"), command)

	inFlight := make(chan *httptest.ResponseRecorder, 1)
	go func() { inFlight <- request("wait") }()
	select {
	case response := <-inFlight:
		t.Fatalf("long poll returned before command was queued: %d %s", response.Code, response.Body.String())
	case <-time.After(100 * time.Millisecond):
	}
	queue(30, 2)
	testLegacyJSON(t, <-inFlight, command)
	testLegacyJSON(t, request("wait"), `{"data":[],"message":null,"status":"OK"}`)
}

type legacyPollFailedFlush struct {
	*httptest.ResponseRecorder
}

func (w *legacyPollFailedFlush) FlushError() error {
	return errors.New("client disconnected")
}

func TestAndroidLegacyFiles(t *testing.T) {
	database := legacyAndroidFixture(t, "it_android_legacy_files")
	execLegacyFixture(t, database, `
		INSERT INTO applicationversions VALUES (1, 'https://mdm.example.test/files/launcher.apk');
		INSERT INTO configurations VALUES (11, 1);
	`)
	root := t.TempDir()
	for file, content := range map[string]string{"launcher.apk": "012345", "data a+b.txt": "abcdef"} {
		if err := os.WriteFile(filepath.Join(root, file), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	router := gin.New()
	router.GET("/files/*name", AndroidLegacyDownload(root, legacyTestSecret, true))
	response := serveLegacyFixture(router, "GET", "/files/launcher.apk", "", map[string]string{"Range": "bytes=2-4"})
	if response.Code != http.StatusPartialContent || response.Body.String() != "234" ||
		response.Header().Get("Content-Range") != "bytes 2-4/6" ||
		response.Header().Get("Content-Type") != "application/vnd.android.package-archive" {
		t.Fatalf("APK range returned %d %s with %v", response.Code, response.Body.String(), response.Header())
	}
	path := "/files/data%20a%2Bb.txt"
	response = serveLegacyFixture(router, "GET", path, "", nil)
	if response.Code != http.StatusForbidden {
		t.Fatalf("unsigned file returned %d", response.Code)
	}
	headers := map[string]string{"X-Request-Signature": legacyFixtureSignature("data a+b.txt")}
	response = serveLegacyFixture(router, "GET", path, "", headers)
	if response.Code != http.StatusOK || response.Body.String() != "abcdef" ||
		!strings.HasPrefix(response.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatalf("signed download returned %d %s with %v", response.Code, response.Body.String(), response.Header())
	}
	headers["If-Modified-Since"] = time.Now().Add(time.Hour).UTC().Format(http.TimeFormat)
	if response := serveLegacyFixture(router, "GET", path, "", headers); response.Code != http.StatusNotModified {
		t.Fatalf("cache validation returned %d", response.Code)
	}
}

func TestAndroidLegacyDownloadPublishedAPK(t *testing.T) {
	const name = "test+app 1.xapk"
	const path = "/files/test%2Bapp%201.xapk"
	const baseURL = "https://mdm.example.test"
	if got := androidAPKFileURL(baseURL, "", name); got != baseURL+path {
		t.Fatalf("published URL = %q", got)
	}
	directoryName := "customer+one"
	customer := legacyFileCustomerRow{FilesDir: &directoryName}
	var files LegacyFileWrites
	files.BaseURL = baseURL
	localName, ok := files.localApplicationFile(customer, androidAPKFileURL(baseURL, directoryName, name))
	if !ok || localName != name {
		t.Fatalf("published URL resolves to %q, local=%t", localName, ok)
	}
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, name), []byte("xapk"), 0600); err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.GET("/files/*name", AndroidLegacyDownload(directory, legacyTestSecret, true))
	response := serveLegacyFixture(router, "GET", path, "", map[string]string{
		"X-Request-Signature": legacyFixtureSignature("test%2Bapp%201.xapk"),
	})
	if response.Code != http.StatusOK || response.Body.String() != "xapk" {
		t.Fatalf("published download returned %d %q", response.Code, response.Body.String())
	}
}

func TestAndroidLegacyPlugins(t *testing.T) {
	database := legacyAndroidFixture(t, "it_android_legacy_plugins",
		"testdata/liquibase/plugin.changelog.xml",
		"testdata/liquibase/devicereset.changelog.xml",
		"testdata/liquibase/devicelog.postgres.changelog.xml",
		"testdata/liquibase/deviceinfo.changelog.xml",
		"testdata/liquibase/devicelocation.changelog.xml")
	execLegacyFixture(t, database, `
		INSERT INTO plugins (id, identifier, name) VALUES (101, 'devicelog', 'Logs'), (102, 'deviceinfo', 'Info');
		INSERT INTO pluginsdisabled (pluginid, customerid) VALUES (101, 3), (102, 3);
		INSERT INTO plugin_devicereset_status (customerid, deviceid, factoryreset, reboot, lock, passwordreset)
			VALUES (2, 10, true, true, true, 'fixture');
		INSERT INTO configurations (id) VALUES (11), (12);
		INSERT INTO groups VALUES (7);
		INSERT INTO devicegroups VALUES (10, 7);
		INSERT INTO applications VALUES (1, 'local.app', 2), (2, 'shared.app', 1), (3, 'unavailable.app', 3);
		INSERT INTO plugin_devicelog_settings (id, customerid) VALUES (1, 2);
		INSERT INTO plugin_devicelog_settings_rules
			(id, settingid, name, applicationid, severity, filter, groupid, configurationid) VALUES
			(1, 1, 'base', 1, 'INFO', null, null, null),
			(2, 1, 'configuration', 1, 'DEBUG', 'config', null, 11),
			(3, 1, 'group', 1, 'WARNING', 'group', 7, null),
			(4, 1, 'device', 1, 'ERROR', 'device', null, null),
			(5, 1, 'shared', 2, 'VERBOSE', null, null, null);
		INSERT INTO plugin_devicelog_setting_rule_devices VALUES (4, 10);
		INSERT INTO plugin_deviceinfo_settings (customerid, intervalmins, senddata) VALUES (2, 25, true);
	`)
	router := gin.New()
	router.POST("/reset/:number", AndroidFactoryResetAcknowledged.Handler)
	router.POST("/reboot/:number", AndroidRebootAcknowledged.Handler)
	router.POST("/password/:number", AndroidPasswordResetAcknowledged.Handler)
	router.GET("/rules/:deviceNumber", AndroidLegacyLogRules)
	router.POST("/logs/:deviceNumber", AndroidLegacyUploadLogs(middleware.NewLegacyClientIP("", "").Resolve))
	router.GET("/settings/:deviceNumber", AndroidLegacyDeviceInfoSettings)
	router.PUT("/detail/:deviceNumber", AndroidLegacyUploadDeviceInfo)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		return serveLegacyFixture(router, method, path, body, nil)
	}
	const ok = `{"data":null,"message":null,"status":"OK"}`
	for _, path := range []string{"/reset/old%20phone", "/reboot/phone", "/password/phone", "/password/phone"} {
		testLegacyJSON(t, call("POST", path, "{}"), ok)
	}
	testLegacyJSON(t, call("POST", "/password/unknown", "{}"), `{"data":null,"message":"error.notfound.device","status":"ERROR"}`)
	var rowsMatch bool
	if err := database.Raw(`SELECT NOT factoryreset AND NOT reboot AND lock AND passwordreset IS NULL
		FROM plugin_devicereset_status WHERE deviceid = 10`).Scan(&rowsMatch).Error; err != nil || !rowsMatch {
		t.Fatalf("confirmations changed unexpected columns, match %v error %v", rowsMatch, err)
	}

	testLegacyJSON(t, call("GET", "/rules/phone", ""), `{"data":[{"packageId":"shared.app","logLevel":5},{"packageId":"local.app","logLevel":1,"filter":"device"}],"message":null,"status":"OK"}`)
	testLegacyJSON(t, call("POST", "/logs/phone", `[
		{"timestamp":212,"packageId":"local.app","logLevel":3,"message":"OK"},
		{"timestamp":213,"packageId":"unavailable.app","logLevel":4,"message":"other tenant"},
		{"timestamp":214,"packageId":"shared.app","logLevel":23,"message":"unknown level"}
	]`), ok)
	if err := database.Raw(`SELECT count(*) = 2 AND bool_and(customerid = 2 AND deviceid = 10 AND (
		(applicationid = 1 AND severityorder = 3 AND severity = 'INFO' AND createtime = 212) OR
		(applicationid = 2 AND severityorder = 0 AND severity = 'NONE' AND createtime = 214))) FROM plugin_devicelog_log`).Scan(&rowsMatch).Error; err != nil || !rowsMatch {
		t.Fatalf("unexpected persisted log rows, match %v error %v", rowsMatch, err)
	}

	testLegacyJSON(t, call("GET", "/settings/phone", ""), `{"data":{"intervalMins":25,"sendData":true},"message":null,"status":"OK"}`)
	const disabled = `{"data":null,"message":"error.resource.disabled","status":"ERROR"}`
	testLegacyJSON(t, call("GET", "/settings/other", ""), disabled)
	testLegacyJSON(t, call("GET", "/rules/other", ""), disabled)
	testLegacyJSON(t, call("PUT", "/detail/phone", `[{"ts":400,"device":{"batteryLevel":42,"usbStorage":true},
		"wifi":{"ssid":"main"},"gps":{"lat":10,"lon":20,"alt":9},"mobile":{"carrier":"one"},
		"mobile2":{"carrier":"two","simState":"READY"}}]`), ok)
	if err := database.Raw(`SELECT p.customerid = 2 AND p.ts = 400 AND d.batterylevel = 42 AND d.usbstorage
		AND w.ssid = 'main' AND g.alt = 9 AND m.carrier = 'one' AND m2.carrier = 'two' AND m2.simstate = 'READY'
		AND l.source = 'deviceinfo' AND l.lat = 10 AND l.lon = 20 AND l.ts = 400
		FROM plugin_deviceinfo_deviceparams p
		JOIN plugin_deviceinfo_deviceparams_device d ON d.recordid = p.id
		JOIN plugin_deviceinfo_deviceparams_wifi w ON w.recordid = p.id
		JOIN plugin_deviceinfo_deviceparams_gps g ON g.recordid = p.id
		JOIN plugin_deviceinfo_deviceparams_mobile m ON m.recordid = p.id
		JOIN plugin_deviceinfo_deviceparams_mobile2 m2 ON m2.recordid = p.id
		JOIN plugin_devicelocation_history l ON l.deviceid = p.deviceid
		WHERE p.deviceid = 10`).Scan(&rowsMatch).Error; err != nil || !rowsMatch {
		t.Fatalf("unexpected telemetry rows, match %v error %v", rowsMatch, err)
	}
}
