package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/testsupport"
)

func TestAndroidSyncApplicationSettingsWithJavaSchema(t *testing.T) {
	database := testsupport.OpenSchema(t, "it_android_sync_app_settings")
	previous := db.DB
	db.DB = database
	t.Cleanup(func() { db.DB = previous })

	if err := database.Exec(`
		CREATE TABLE customers (id integer PRIMARY KEY, master boolean);
		CREATE TABLE devices (id integer PRIMARY KEY, customerid integer, number text UNIQUE, oldnumber text);
		CREATE TABLE applications (id integer PRIMARY KEY, customerid integer, pkg text, name text);
		CREATE TABLE applicationversions (applicationid int, version text);
		CREATE TABLE deviceapplicationsettings (
			id serial PRIMARY KEY, extrefid int REFERENCES devices(id), applicationid int REFERENCES applications(id),
			name varchar(200) NOT NULL, type text NOT NULL, value text, readonly bool NOT NULL,
			lastupdate bigint NOT NULL, comment text, variable bool NOT NULL
		);
		INSERT INTO customers VALUES (1, true), (2, false), (3, false);
		INSERT INTO devices VALUES (1, 2, 'phone', 'old-phone'), (2, 3, 'other-phone', NULL);
		INSERT INTO applications VALUES (1, 1, 'shared', 'A shared'), (2, 2, 'local', 'Local'),
			(3, 3, 'foreign', 'Foreign'), (4, 2, 'shared', 'Local override'), (5, 2, 'retired', 'Retired');
		INSERT INTO applicationversions VALUES (1, 'v1'), (2, 'v1'), (3, 'v1'), (4, 'v1');
		INSERT INTO deviceapplicationsettings (extrefid, applicationid, name, type, value, readonly, lastupdate, comment, variable)
		VALUES (1, 2, 'equal', 'STRING', 'old', false, 10, 'old comment', true),
			(1, 2, 'stale', 'STRING', 'saved', true, 20, 'keep comment', true),
			(1, 5, 'removed', 'STRING', 'old', false, 5, NULL, false),
			(2, 3, 'unrelated', 'STRING', 'saved', false, 0, NULL, false);
	`).Error; err != nil {
		t.Fatalf("create Java application settings fixture: %v", err)
	}

	const path = "/rest/public/sync/applicationSettings/"
	router := gin.New()
	router.POST(path+":deviceId", AndroidSyncApplicationSettings)
	post := func(number, body, status, message string) {
		t.Helper()
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, path+number, strings.NewReader(body)))
		var response struct {
			Status  string  `json:"status"`
			Message *string `json:"message"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil || recorder.Code != http.StatusOK ||
			response.Status != status || (message == "" && response.Message != nil) ||
			(message != "" && (response.Message == nil || *response.Message != message)) {
			t.Fatalf("POST %s returned %d %s, want %s %s", number, recorder.Code, recorder.Body.String(), status, message)
		}
	}
	post("old-phone", `[]`, "ERROR", "error.notfound.device")
	post("phone", `[
		{"packageId":"local","name":"equal","type":2,"value":"22","readonly":true,"lastUpdate":10,"variable":true},
		{"packageId":"local","name":"equal","type":2,"value":"99","lastUpdate":30},
		{"packageId":"local","name":"stale","value":"outdated","lastUpdate":19},
		{"packageId":"local","name":"blank","value":" \t\n"},
		{"packageId":"local","name":"null","value":null},
		{"packageId":"foreign","name":"foreign","value":"ignore"},
		{"packageId":"missing","name":"missing","value":"ignore"},
		{"packageId":"retired","name":"removed","value":"new","lastUpdate":5},
		{"packageId":"local","name":"default","type":99,"value":"text"},
		{"packageId":"shared","name":"shared","type":3,"value":"true"}
	]`, "OK", "")
	post("phone", `[null]`, "ERROR", "error.internal.server")
	post("phone", `[{"packageId":"local","name":"`+strings.Repeat("x", 201)+`","value":"invalid"}]`, "ERROR", "error.internal.server")
	var rows []androidDeviceApplicationSetting
	if err := database.Table("deviceapplicationsettings").Order("extrefid, name").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 5 {
		t.Fatalf("saved %d settings, want 5", len(rows))
	}
	for i, want := range []struct {
		device, app                int
		name, kind, value, comment string
		readonly, variable         bool
		lastUpdate                 int64
	}{
		{1, 2, "default", "STRING", "text", "", false, false, 0},
		{1, 2, "equal", "INTEGER", "22", "", true, false, 10},
		{1, 4, "shared", "BOOLEAN", "true", "", false, false, 0},
		{1, 2, "stale", "STRING", "saved", "keep comment", true, true, 20},
		{2, 3, "unrelated", "STRING", "saved", "", false, false, 0},
	} {
		got := rows[i]
		if got.DeviceID != want.device || got.ApplicationID != want.app || got.Name != want.name || got.Type != want.kind ||
			got.Value == nil || *got.Value != want.value || got.Readonly != want.readonly || got.Variable != want.variable ||
			got.LastUpdate != want.lastUpdate || (want.comment == "" && got.Comment != nil) ||
			(want.comment != "" && (got.Comment == nil || *got.Comment != want.comment)) {
			t.Errorf("row %d = %+v, want %+v", i, got, want)
		}
	}
}
