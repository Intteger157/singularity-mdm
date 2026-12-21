package handlers

import (
	"crypto/md5"
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/middleware"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/testsupport"
	"github.com/gin-gonic/gin"
)

func TestAndroidSyncConfigurationWithJavaSchema(t *testing.T) {
	database := testsupport.OpenSchema(t, "it_android_sync_configuration")
	previous := db.DB
	db.DB = database
	t.Cleanup(func() { db.DB = previous })
	exec := func(sql string) {
		t.Helper()
		if err := database.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	assert := func(query string) {
		t.Helper()
		var ok bool
		if err := database.Raw(query).Scan(&ok).Error; err != nil || !ok {
			t.Fatalf("assertion failed: %s (error: %v)", query, err)
		}
	}
	exec(`CREATE TABLE customers (id int PRIMARY KEY, name text NOT NULL, filesdir text NOT NULL, master bool NOT NULL, devicelimit int NOT NULL);
		CREATE TABLE configurations (id int PRIMARY KEY, customerid int NOT NULL REFERENCES customers(id), qrcodekey text UNIQUE, password text,
			usedefaultdesignsettings bool, backgroundcolor text, textcolor text, backgroundimageurl text, iconsize text, desktopheader text,
			desktopheadertemplate text, kioskmode bool, kioskhome bool, kioskrecents bool, contentappid int, orientation int, apppermissions text,
			requestupdates text, downloadupdates text, autobrightness bool, brightness int, managetimeout bool, timeout int, managevolume bool,
			volume int, newserverurl text, usbStorage bool, displaystatus bool, blockstatusbar bool, systemupdatetype int, systemupdatefrom text,
			systemupdateto text, scheduleappupdate bool, appupdatefrom text, appupdateto text);
		CREATE TABLE groups (id int PRIMARY KEY, customerid int NOT NULL REFERENCES customers(id));
		CREATE TABLE settings (customerid int PRIMARY KEY REFERENCES customers(id), createnewdevices bool NOT NULL,
			newdeviceconfigurationid int, newdevicegroupid int, backgroundcolor text, textcolor text, backgroundimageurl text, iconsize text,
			desktopheader text, desktopheadertemplate text, customsend1 bool, customsend2 bool, customsend3 bool, senddescription bool);
		CREATE TABLE devices (id serial PRIMARY KEY, customerid int NOT NULL REFERENCES customers(id),
			configurationid int NOT NULL REFERENCES configurations(id), number varchar(100) NOT NULL UNIQUE,
			oldnumber varchar(100), info text, infojson jsonb, lastupdate bigint, enrolltime bigint, imeiupdatets bigint,
			imei text, phone text, description text, custom1 text, custom2 text, custom3 text);
		CREATE TABLE devicegroups (deviceid int REFERENCES devices(id), groupid int REFERENCES groups(id));
		CREATE TABLE applications (id int PRIMARY KEY, customerid int REFERENCES customers(id), pkg text, type text, name text, latestversion int,
			showicon bool, usekiosk bool, system bool, runafterinstall bool, runatboot bool, icontext text, iconid int, intent text);
		CREATE TABLE applicationversions (id int PRIMARY KEY, applicationid int REFERENCES applications(id), version text, versioncode int,
			url text, split bool, urlarm64 text, urlarmeabi text);
		CREATE TABLE configurationapplications (configurationid int, applicationversionid int, showicon bool, remove bool,
			screenorder int, keycode int, bottom bool, longtap bool);
		CREATE TABLE configurationapplicationparameters (configurationid int, applicationid int, skipversioncheck bool);
		CREATE TABLE icons (id int PRIMARY KEY, fileid int);
		CREATE TABLE uploadedfiles (id int PRIMARY KEY, devicepath text, uploadtime bigint, replacevariables bool, external bool, externalurl text, filepath text);
		CREATE TABLE configurationfiles (id int PRIMARY KEY, configurationid int, devicepath text, fileid int, remove bool);
		CREATE TABLE configurationapplicationsettings (extrefid int, applicationid int, name text, type text, value text, readonly bool, lastupdate bigint, variable bool);
		CREATE TABLE deviceapplicationsettings (LIKE configurationapplicationsettings);
		INSERT INTO customers VALUES (1, 'Default', 'old tenant', false, 0);
		INSERT INTO configurations (id, customerid, qrcodekey, password, usedefaultdesignsettings, kioskmode, kioskhome, kioskrecents, contentappid,
			orientation, apppermissions, requestupdates, downloadupdates, autobrightness, brightness, managetimeout, timeout, managevolume, volume,
			newserverurl, usbstorage, displaystatus, blockstatusbar, systemupdatetype, systemupdatefrom, systemupdateto, scheduleappupdate, appupdatefrom)
		VALUES (7, 1, 'qr-default', 'secret', true, true, false, true, 12, 1, 'ASKLOCATION', 'WIFI', 'WIFI', false, 25, false, 33, true, 5,
			'https://mdm.example.test/next', false, false, true, 2, '08:30', '17:30', false, '09:00');
		INSERT INTO groups VALUES (5, 1);
		INSERT INTO settings VALUES (1, false, 7, 5, '#001122', '#ffffff', 'back.png', 'LARGE', 'TEMPLATE', 'Тест <&> %NUMBER%', true, false, false, true);
		INSERT INTO devices (customerid, configurationid, number, oldnumber, infojson, lastupdate, imei, phone, description, custom1, custom2)
		VALUES (1, 7, 'current', 'previous', '{"imei":"previous-imei","serial":"serial-a"}', 12, 'old-imei', '+1234', 'Desk A', 'shown', 'hidden');
		INSERT INTO applications VALUES (1, 1, 'com.example.app', 'app', 'App', 12, true, true, false, false, true, '', 1, NULL);
		INSERT INTO applicationversions VALUES (12, 1, '1.0', 13, 'base.apk', true, 'a64.apk', 'a32.apk');
		INSERT INTO configurationapplications VALUES (7, 12, NULL, false, 0, NULL, true, false);
		INSERT INTO configurationapplicationparameters VALUES (7, 1, true);
		INSERT INTO icons VALUES (1, 1);
		INSERT INTO uploadedfiles VALUES (1, 'default', 1234, true, false, NULL, 'icon a+b*~.png'),
			(2, 'external', 1235, false, true, 'https://files.example.test/content?a=1&b=2', NULL);
		INSERT INTO configurationfiles VALUES (1, 7, 'override', 1, false), (2, 7, NULL, 2, false),
			(3, 7, 'remove', NULL, true), (4, 7, 'skip', NULL, false), (5, 7, NULL, NULL, true);
		INSERT INTO configurationapplicationsettings VALUES (7, 1, 'url', 'STRING', 'base', true, 12, false), (7, 1, 'int', 'INTEGER', '23', true, 13, false);
		INSERT INTO deviceapplicationsettings VALUES (1, 1, 'url', 'STRING', '%NUMBER%/%IMEI%/%PHONE%/%DESCRIPTION%/%CUSTOM1%/%CUSTOM2%/%CUSTOM3%', false, 14, true),
			(1, 1, 'int', 'INTEGER', '   ', false, 15, false);`)
	const secret = "fixture-only-secret"
	const path = "/rest/public/sync/configuration/"
	const baseURL = "https://mdm.example.test/legacy"
	const notFound = "error.notfound.device"
	resolver := middleware.NewLegacyClientIP("192.0.2.10", "X-Real-IP")
	router := gin.New()
	options := AndroidConfigurationOptions{BaseURL: baseURL, HashSecret: secret,
		SecureEnrollment: true, PreventDuplicateEnrollment: true, AppName: "Test app", Vendor: "Test vendor"}
	handler := AndroidSyncConfiguration(options, resolver.Resolve)
	router.GET(path+":deviceId", handler)
	router.POST(path+":deviceId", handler)
	request := func(method, number, body, arch string, signed bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path+number, strings.NewReader(body))
		req.RemoteAddr = "192.0.2.10:8888"
		req.Header.Set("X-Real-IP", "198.51.100.10")
		if arch != "" {
			req.Header.Set("X-CPU-Arch", arch)
		}
		if signed {
			req.Header.Set("X-Request-Signature", fmt.Sprintf("%x", sha1.Sum([]byte(secret+number))))
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		return response
	}
	check := func(method, number, body, arch, wantMessage string, signed bool) string {
		t.Helper()
		response := request(method, number, body, arch, signed)
		payload := response.Body.String()
		if response.Code != http.StatusOK {
			t.Fatalf("%s %s returned %d: %s", method, number, response.Code, payload)
		}
		if wantMessage != "" {
			var failure struct{ Status, Message string }
			if err := json.Unmarshal(response.Body.Bytes(), &failure); err != nil || failure.Status != "ERROR" || failure.Message != wantMessage ||
				response.Header().Get("X-Response-Signature") != "" || response.Header().Get("X-IP-Address") != "" {
				t.Fatalf("%s %s returned %s, want unsigned %s", method, number, payload, wantMessage)
			}
			return ""
		}
		const envelope = `{"status":"OK","message":null,"data":`
		if !strings.HasPrefix(payload, envelope) || !strings.HasSuffix(payload, "}") || !json.Valid(response.Body.Bytes()) {
			t.Fatalf("%s %s returned unexpected envelope %s", method, number, payload)
		}
		// Match the extraction and whitespace removal in GetServerConfigTask.
		data := payload[len(envelope) : len(payload)-1]
		compact := regexp.MustCompile(`[ \t\n\x0B\f\r]`).ReplaceAllString(data, "")
		wantSignature := fmt.Sprintf("%X", sha1.Sum([]byte(secret+compact)))
		if response.Header().Get("X-Response-Signature") != wantSignature || response.Header().Get("X-IP-Address") != "198.51.100.10" {
			t.Fatalf("%s %s returned invalid signature or client IP", method, number)
		}
		return data
	}
	check(http.MethodGet, "previous", "", "", "error.permission.denied", false)
	responseWithWrongSignature := httptest.NewRecorder()
	wrongSignature := httptest.NewRequest(http.MethodGet, path+"previous", nil)
	wrongSignature.Header.Set("X-Request-Signature", fmt.Sprintf("%x", sha1.Sum([]byte(secret+"current"))))
	router.ServeHTTP(responseWithWrongSignature, wrongSignature)
	if !strings.Contains(responseWithWrongSignature.Body.String(), `"error.permission.denied"`) {
		t.Fatal("a signature for the current number was accepted for the old number")
	}
	check(http.MethodGet, "missing", "", "", notFound, true)
	check(http.MethodPost, "current", "{}", "", "error.duplicate.device", true)
	assert(`SELECT enrolltime IS NULL AND oldnumber='previous' FROM devices WHERE id=1`)
	if response := request(http.MethodPost, "current", "{", "", true); response.Code != http.StatusBadRequest {
		t.Fatalf("malformed enrollment returned %d, want 400", response.Code)
	}
	data := check(http.MethodGet, "previous", "", "armeabi-v7a", "", true)
	var response androidConfigurationData
	if err := json.Unmarshal([]byte(data), &response); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"newNumber":"current"`, `"iconSize":"140"`, fmt.Sprintf(`"password":"%X"`, md5.Sum([]byte("secret"))),
		`"autoBrightness":false`, `"brightness":25`, `"volume":5`, `"requestUpdates":"network"`, `"appPermissions":"asklocation"`,
		`"downloadUpdates":"wifi"`, `"mainApp":"com.example.app"`, `"custom1":"shown"`, `"description":"Desk A"`, `"systemUpdateFrom":"08:30"`,
		`"usbStorage":false`, `"kioskRecents":true`, `"lockStatusBar":true`, `"appName":"Test app"`, `"vendor":"Test vendor"`} {
		if !strings.Contains(data, field) {
			t.Errorf("missing configuration field %s in %s", field, data)
		}
	}
	for _, omitted := range []string{`"timeout"`, `"manageTimeout"`, `"kioskHome"`, `"custom2"`, `"factoryReset"`, `"scheduleAppUpdate"`} {
		if strings.Contains(data, omitted+":") {
			t.Errorf("unexpected field %s", omitted)
		}
	}
	if response.Title == nil || *response.Title != "Тест <&> %NUMBER%" {
		t.Fatalf("design template = %v", response.Title)
	}
	if len(response.Applications) != 1 || response.Applications[0].Code != 13 || response.Applications[0].URL == nil || *response.Applications[0].URL != "a32.apk" ||
		response.Applications[0].Icon == nil || *response.Applications[0].Icon != baseURL+"/files/old+tenant/icon+a%2Bb*%7E.png" || !response.Applications[0].SkipVersion {
		t.Fatalf("unexpected applications in %s", data)
	}
	if len(response.Files) != 3 || response.Files[0].URL == nil || *response.Files[0].URL != baseURL+"/files/old tenant/icon a+b*~.png" ||
		!response.Files[0].VarContent || response.Files[1].URL == nil || *response.Files[1].URL != "https://files.example.test/content?a=1&b=2" || !response.Files[2].Remove {
		t.Fatalf("unexpected files in %s", data)
	}
	if len(response.ApplicationSettings) != 2 || response.ApplicationSettings[0].Type != 2 || response.ApplicationSettings[0].Value != "23" ||
		response.ApplicationSettings[1].Value != "current/old-imei/+1234/Desk A/shown/hidden/" || !response.ApplicationSettings[1].Variable {
		t.Fatalf("unexpected application settings in %s", data)
	}
	assert(`SELECT oldnumber='previous' AND enrolltime IS NOT NULL AND lastupdate=12 FROM devices WHERE id=1`)
	exec(`UPDATE devices SET enrolltime=10 WHERE id=1;
		CREATE TABLE plugin_devicereset_status (deviceid int, customerid int, factoryreset bool, reboot bool, lock bool, lockmessage text, passwordreset text);
		CREATE TABLE plugin_deviceremote_session (deviceid int, customerid int, sessionid text, password text, status text);
		CREATE TABLE plugin_deviceremote_settings (customerid int, serverurl text, serversecret text);
		INSERT INTO plugin_devicereset_status VALUES (1, 1, true, true, true, 'Locked', 'temporary');
		INSERT INTO plugin_deviceremote_session VALUES (1, 1, 'session', 'test-pwd', 'pending');
		INSERT INTO plugin_deviceremote_settings VALUES (1, ' https://remote.example.test ', 'test-remote-secret');`)
	data = check(http.MethodGet, "serial-a", "", "", "", true)
	for _, field := range []string{`"newNumber":"current"`, `"url":"a64.apk"`, `"factoryReset":true`, `"reboot":true`, `"lock":true`,
		`"lockMessage":"Locked"`, `"passwordReset":"temporary"`, `"remoteControlStart":true`, `"remoteControlSessionId":"session"`,
		`"remoteControlServerUrl":"https://remote.example.test/"`, `"remoteControlSecret":"test-remote-secret"`} {
		if !strings.Contains(data, field) {
			t.Errorf("missing plugin or lookup field %s", field)
		}
	}
	assert(`SELECT oldnumber IS NULL AND enrolltime=10 FROM devices WHERE id=1`)
	check(http.MethodGet, "previous", "", "", notFound, true)
	check(http.MethodGet, "previous-imei", "", "", "", true)
	exec(`UPDATE plugin_devicereset_status SET lock=false; UPDATE plugin_deviceremote_session SET status='stopped';`)
	data = check(http.MethodGet, "current", "", "x86", "", true)
	if !strings.Contains(data, `"lock":false`) || !strings.Contains(data, `"remoteControlStop":true`) || !strings.Contains(data, `"url":"base.apk"`) || strings.Contains(data, `"newNumber"`) {
		t.Fatalf("unexpected unlock, active number or x86 configuration: %s", data)
	}
	check(http.MethodPost, "no-body", "", "", "error.internal.server", true)
	check(http.MethodPost, "qr-one", `{"configuration":"qr-default"}`, "", "", true)
	assert(`SELECT d.customerid=1 AND d.configurationid=7 AND d.lastupdate=0 AND dg.groupid=5
		FROM devices d JOIN devicegroups dg ON d.id=dg.deviceid WHERE d.number='qr-one'`)
	exec(`UPDATE settings SET createnewdevices=true WHERE customerid=1;`)
	check(http.MethodGet, "created-by-get", "", "", "", true)
	assert(`SELECT d.enrolltime IS NOT NULL AND dg.groupid=5 FROM devices d JOIN devicegroups dg ON d.id=dg.deviceid WHERE d.number='created-by-get'`)
	exec(`INSERT INTO customers VALUES (2, 'Second', 'tenant2', false, 1), (3, 'Shared', 'shared', true, 0);
		INSERT INTO configurations (id, customerid, qrcodekey, password, iconsize, desktopheader) VALUES (8, 2, 'qr-second', 'pw', 'MEDIUM', 'DEVICE_ID');
		INSERT INTO groups VALUES (6, 2);
		INSERT INTO applications (id, customerid, pkg, type, latestversion) VALUES (2, 3, 'shared.app', 'app', 22), (3, 2, 'dup.app', 'app', 23), (4, 3, 'dup.app', 'app', 24);
		INSERT INTO applicationversions (id, applicationid, version, url, split) VALUES (22, 2, '1', 'shared.apk', false), (23, 3, '2', 'local.apk', false), (24, 4, '2', 'common.apk', false);
		INSERT INTO configurationapplications (configurationid, applicationversionid) VALUES (8, 22), (8, 23), (8, 24);`)
	check(http.MethodGet, "no-legacy-auto-create", "", "", notFound, true)
	check(http.MethodPost, "unnamed-customer", `{"configuration":"qr-second"}`, "", notFound, true)
	check(http.MethodPost, "wrong-tenant", `{"customer":"Second","configuration":"qr-default"}`, "", notFound, true)
	data = check(http.MethodPost, "qr-multi", `{"customer":"sEcOnD","configuration":"qr-second","groups":[5,"6",6,"invalid",null]}`, "", "", true)
	assert(`SELECT d.customerid=2 AND d.configurationid=8 AND COUNT(*)=1 AND MIN(dg.groupid)=6 FROM devices d JOIN devicegroups dg ON d.id=dg.deviceid
		WHERE d.number='qr-multi' GROUP BY d.id`)
	if !strings.Contains(data, `"iconSize":"120"`) || !strings.Contains(data, `"title":"deviceId"`) ||
		!strings.Contains(data, `"url":"shared.apk"`) || !strings.Contains(data, `"url":"local.apk"`) || strings.Contains(data, `"url":"common.apk"`) {
		t.Fatalf("unexpected multi-tenant configuration: %s", data)
	}
	check(http.MethodPost, "over-limit", `{"customer":"Second","configuration":"qr-second"}`, "", notFound, true)
	exec(`INSERT INTO customers VALUES (4, 'Limited', 'tenant4', false, 1);
		INSERT INTO configurations (id, customerid, qrcodekey, password) VALUES (9, 4, 'qr-limited', 'pw');`)
	results := make(chan string, 2)
	for _, number := range []string{"limited-one", "limited-two"} {
		go func() {
			results <- request(http.MethodPost, number, `{"customer":"Limited","configuration":"qr-limited"}`, "", true).Body.String()
		}()
	}
	first, second := <-results, <-results
	if strings.Contains(second, `"status":"OK"`) {
		first, second = second, first
	}
	if !strings.Contains(first, `"status":"OK"`) || !strings.Contains(second, notFound) {
		t.Fatalf("concurrent registrations should yield one success and one device limit error, got %s and %s", first, second)
	}
	assert(`SELECT COUNT(*)=1 FROM devices WHERE customerid=4`)

	// A launcher still checks the response signature when enrollment is unsecured.
	options.SecureEnrollment = false
	router = gin.New()
	router.GET(path+":deviceId", AndroidSyncConfiguration(options, resolver.Resolve))
	check(http.MethodGet, "current", "", "", "", false)

	// A bad configuration must leave the old number and enrollment timestamp intact.
	exec(`UPDATE configurations SET password=NULL WHERE id=7;
		UPDATE devices SET oldnumber='previous',enrolltime=NULL WHERE id=1;`)
	check(http.MethodGet, "current", "", "", "error.internal.server", true)
	assert(`SELECT oldnumber='previous' AND enrolltime IS NULL FROM devices WHERE id=1`)
}
