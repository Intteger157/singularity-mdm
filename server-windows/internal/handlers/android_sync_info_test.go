package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/middleware"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/testsupport"
)

func TestAndroidSyncInfoWithJavaSchema(t *testing.T) {
	database := testsupport.OpenSchema(t, "it_android_sync_info")
	previous := db.DB
	db.DB = database
	t.Cleanup(func() { db.DB = previous })

	exec := func(sql string) {
		t.Helper()
		if err := database.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TABLE customers (id int PRIMARY KEY);
		CREATE TABLE configurations (id int PRIMARY KEY);
		CREATE TABLE groups (id int PRIMARY KEY);
		CREATE TABLE settings (customerid int PRIMARY KEY REFERENCES customers(id), createnewdevices bool NOT NULL,
			newdeviceconfigurationid int, newdevicegroupid int);
		CREATE TABLE devices (id serial PRIMARY KEY, customerid int NOT NULL REFERENCES customers(id),
			configurationid int NOT NULL REFERENCES configurations(id), number varchar(100) NOT NULL UNIQUE,
			oldnumber varchar(100), info text, infojson jsonb, lastupdate bigint, enrolltime bigint,
			imeiupdatets bigint, publicip text, custom1 text, custom2 text, custom3 text);
		CREATE TABLE devicegroups (deviceid int REFERENCES devices(id), groupid int REFERENCES groups(id));
		CREATE TABLE applications (id int PRIMARY KEY, pkg text, type text);
		CREATE TABLE applicationversions (id int PRIMARY KEY, applicationid int REFERENCES applications(id), version text, url text);
		CREATE TABLE configurationapplications (configurationid int, applicationversionid int, action int);
		CREATE TABLE configurationapplicationparameters (configurationid int, applicationid int, skipversioncheck bool);
		CREATE TABLE uploadedfiles (id int PRIMARY KEY, devicepath text, uploadtime bigint);
		CREATE TABLE configurationfiles (id int PRIMARY KEY, configurationid int, devicepath text, fileid int, remove bool);
		CREATE TABLE devicestatuses (deviceid int PRIMARY KEY REFERENCES devices(id), configfilesstatus text, applicationsstatus text);
		INSERT INTO customers VALUES (1);
		INSERT INTO configurations VALUES (7), (8);
		INSERT INTO groups VALUES (5);
		INSERT INTO settings VALUES (1, false, 8, 5);
		INSERT INTO devices (customerid, configurationid, number, oldnumber, info, imeiupdatets, custom1, custom2, custom3)
		VALUES (1, 7, 'current', 'previous', '{"imei":"original"}', 123, 'kept', 'replaced', 'cleared');
		INSERT INTO applications VALUES (1, 'required', 'app'), (2, 'remove', 'app'), (3, 'web', 'web'),
			(4, 'system', 'app'), (5, 'skip', 'app');
		INSERT INTO applicationversions VALUES (1, 1, '2.10', 'app.apk'), (2, 2, '1', 'remove.apk'),
			(3, 3, '1', 'https://example.invalid'), (4, 4, '1', NULL), (5, 5, '9', 'skip.apk');
		INSERT INTO configurationapplications VALUES (7, 1, 1), (7, 2, 2), (7, 3, 1), (7, 4, 1), (7, 5, 1);
		INSERT INTO configurationapplicationparameters VALUES (7, 5, true);
		INSERT INTO uploadedfiles VALUES (1, 'default', 3600100), (2, 'plain', 10);
		INSERT INTO configurationfiles VALUES (1, 7, 'override', 1, false), (2, 7, NULL, 2, false);`)

	const path = "/rest/public/sync/info"
	resolver := middleware.NewLegacyClientIP("10.20.0.0/24", "X-Device-IP")
	router := gin.New()
	router.POST(path, resolver.Allowlist(""), AndroidSyncInfo(resolver.Resolve))
	request := func(body, peer, forwarded string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.RemoteAddr = peer
		req.Header.Set("X-Device-IP", forwarded)
		router.ServeHTTP(recorder, req)
		return recorder
	}
	post := func(body, peer, forwarded, wantMessage, wantIP string) {
		t.Helper()
		recorder := request(body, peer, forwarded)
		status := "OK"
		var message any
		if wantMessage != "" {
			status, message = "ERROR", wantMessage
		}
		want, _ := json.Marshal(gin.H{"status": status, "message": message, "data": nil})
		if recorder.Code != http.StatusOK || recorder.Body.String() != string(want) || recorder.Header().Get("X-IP-Address") != wantIP {
			t.Fatalf("POST %s returned %d %s IP=%q, want %s IP=%q", body, recorder.Code, recorder.Body.String(),
				recorder.Header().Get("X-IP-Address"), want, wantIP)
		}
	}
	assert := func(query string) {
		t.Helper()
		var ok bool
		if err := database.Raw(query).Scan(&ok).Error; err != nil || !ok {
			t.Fatalf("assertion failed: %s (error: %v)", query, err)
		}
	}
	post(`{"deviceId":"unknown"}`, "10.20.0.1:1234", "192.0.2.1", "error.notfound.device", "")
	post(`null`, "10.20.0.1:1234", "192.0.2.1", "error.internal.server", "")
	if got := request(`{"deviceId":`, "10.20.0.1:1234", "192.0.2.1"); got.Code != http.StatusBadRequest {
		t.Fatalf("malformed telemetry returned %d", got.Code)
	}
	post(`{"deviceId":"previous","imei":"changed","mdmMode":false,"batteryLevel":0,"custom1":null,
		"custom2":"new","custom3":"","factoryReset":true,"location":{"lat":1,"lon":2},
		"applications":[{"pkg":"required","version":"v2.9","code":5},{"pkg":"skip","version":"1"}],
		"files":[{"path":"override","lastUpdate":100},{"path":"plain","lastUpdate":10}]}`,
		"10.20.0.1:1234", "192.0.2.3", "", "192.0.2.3")
	assert(`SELECT oldnumber = 'previous' AND info::jsonb = infojson AND NOT jsonb_exists(infojson, 'factoryReset')
		AND NOT jsonb_exists(infojson->'applications'->0, 'code') AND infojson->'applications'->0->'configurations' = '[]'::jsonb
		AND infojson->'permissions' = '[]'::jsonb AND infojson->>'mdmMode' = 'false' AND infojson->>'batteryLevel' = '0'
		AND custom1 = 'kept' AND custom2 = 'new' AND custom3 = '' AND publicip = '192.0.2.3'
		AND enrolltime = lastupdate AND imeiupdatets > 123 FROM devices WHERE id=1`)
	assert(`SELECT configfilesstatus = 'UP_TO_DATE' AND applicationsstatus = 'VERSION_MISMATCH' FROM devicestatuses WHERE deviceid=1`)
	var enrolled, imeiChanged int64
	if err := database.Raw(`SELECT enrolltime FROM devices WHERE id=1`).Scan(&enrolled).Error; err != nil {
		t.Fatal(err)
	}
	if err := database.Raw(`SELECT imeiupdatets FROM devices WHERE id=1`).Scan(&imeiChanged).Error; err != nil {
		t.Fatal(err)
	}

	exec(`CREATE TABLE plugin_devicelocation_latest (deviceid int PRIMARY KEY REFERENCES devices(id),
		customerid int, lat double precision, lon double precision, ts bigint, source text);
		CREATE TABLE plugin_devicelocation_history (deviceid int REFERENCES devices(id), customerid int,
			lat double precision CHECK (lat <= 90), lon double precision, ts bigint, source text);
		INSERT INTO customers VALUES (2);
		UPDATE settings SET createnewdevices = true;`)
	post(`{"deviceId":"current","imei":"changed","location":{"lat":10,"lon":20,"ts":5},
		"applications":[{"pkg":"required","version":"2.10"},{"pkg":"skip","version":"1"}],
		"files":[{"path":"override","lastUpdate":99}]}`,
		"198.51.100.1:1234", "192.0.2.3", "", "198.51.100.1")
	assert(fmt.Sprintf(`SELECT oldnumber IS NULL AND enrolltime = %d AND imeiupdatets = %d AND lastupdate >= enrolltime
		AND publicip = '198.51.100.1' FROM devices WHERE id=1`, enrolled, imeiChanged))
	assert(`SELECT configfilesstatus = 'MISSING' AND applicationsstatus = 'SUCCESS' FROM devicestatuses WHERE deviceid=1`)
	assert(`SELECT customerid = 1 AND ts = 5 AND lat = 10 AND lon = 20 AND source = 'sync'
		FROM plugin_devicelocation_latest WHERE deviceid=1`)
	post(`{"deviceId":"current","location":{"lat":11,"lon":22,"ts":4}}`, "10.20.0.1:1234", "192.0.2.3", "", "192.0.2.3")
	post(`{"deviceId":"current","location":{"lat":91,"lon":22}}`, "10.20.0.1:1234", "192.0.2.3", "", "192.0.2.3")
	assert(`SELECT ts = 4 AND lat = 11 FROM plugin_devicelocation_latest WHERE deviceid=1`)
	assert(`SELECT count(*)=2 FROM plugin_devicelocation_history WHERE deviceid=1 AND source='sync'`)
	assert(`SELECT infojson->'files' = '[]'::jsonb AND infojson->'applications' = '[]'::jsonb
		AND infojson->'location'->>'lat' = '91' FROM devices WHERE id=1`)
	assert(`SELECT configfilesstatus = 'MISSING' AND applicationsstatus = 'FAILURE' FROM devicestatuses WHERE deviceid=1`)
	post(`{"deviceId":"previous"}`, "10.20.0.1:1234", "192.0.2.3", "error.notfound.device", "")
	post(`{"deviceId":"new"}`, "10.20.0.1:1234", "192.0.2.3", "error.notfound.device", "")
	exec(`DELETE FROM customers WHERE id=2;`)
	start := time.Now().UnixMilli()
	post(`{"deviceId":"new","location":{"lat":0,"lon":0},"files":null}`, "10.20.0.1:1234", "192.0.2.3", "", "192.0.2.3")
	assert(fmt.Sprintf(`SELECT d.customerid=1 AND d.configurationid=8 AND g.groupid=5 AND d.enrolltime=d.lastupdate
		AND NOT jsonb_exists(d.infojson, 'files') AND l.ts >= %d AND l.lat=0 AND l.lon=0
		FROM devices d JOIN devicegroups g ON g.deviceid=d.id JOIN plugin_devicelocation_latest l ON l.deviceid=d.id
		WHERE d.number='new'`, start))
}
