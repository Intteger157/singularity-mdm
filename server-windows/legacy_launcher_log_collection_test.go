package main

import (
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/handlers"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/testsupport"
)

func TestLauncherLogCollectionPostgres(t *testing.T) {
	database := testsupport.OpenSchema(t, "it_launcher_log_collection")
	original := db.DB
	db.DB = database
	t.Cleanup(func() { db.DB = original })
	createLegacyTransitionFixture(t, database)

	if err := database.Exec(`
		INSERT INTO devices (id,customerid,configurationid,number) VALUES (45,2,11,'terminal-copy');
		INSERT INTO devicegroups VALUES (45,31);
		INSERT INTO applications (id,name,pkg,customerid) VALUES (50,'Launcher','com.hmdm.launcher',1);
		INSERT INTO plugin_devicelog_log (customerid,deviceid,applicationid,createtime,severity,severityorder,message)
			VALUES (2,45,50,1750000000000,'ERROR',1,'other device record');
	`).Error; err != nil {
		t.Fatal(err)
	}
	t.Setenv("GO_LEGACY_TRANSITION_ENABLED", "true")
	t.Setenv("GO_LEGACY_CONSOLE_ADMIN_ENABLED", "true")
	t.Setenv("GO_ANDROID_PUBLIC_PLUGINS_ENABLED", "true")
	t.Setenv("GO_LEGACY_CONSOLE_ALLOWED_IPS", "192.0.2.2")
	t.Setenv("GO_LEGACY_DEVICE_ALLOWED_IPS", "192.0.2.2")
	t.Setenv("GO_ANDROID_MQTT_URL", "")
	router := gin.New()
	registerRoutes(router, handlers.NewWindowsHandler(), catalogSecret, nil)

	request := func(method, path, body, login string, want ...string) string {
		t.Helper()
		response := catalogRequest(t, router, method, path, body, login, "192.0.2.2")
		if response.Code != http.StatusOK {
			t.Fatalf("%s %s: %d %s", method, path, response.Code, response.Body)
		}
		result := response.Body.String()
		for _, part := range want {
			if !strings.Contains(result, part) {
				t.Fatalf("%s %s: expected %q in %s", method, path, part, result)
			}
		}
		return result
	}
	const base = "/rest/plugins/devicelog/log"
	const collection = base + "/private/devices/41/collection"
	const enable = `{"enabled":true}`
	const disable = `{"enabled":false}`
	const ok = `"status":"OK"`
	request("GET", collection, "", "operator", ok, `"enabled":false`, `"collecting":false`, `"available":true`)
	request("PUT", collection, enable, "viewer", "error.permission.denied")
	request("PUT", collection, enable, "outsider", `"status":"ERROR"`)
	request("PUT", collection, enable, "operator", ok)
	request("PUT", collection, enable, "operator", ok)
	request("GET", collection, "", "operator", ok, `"enabled":true`, `"collecting":true`)
	request("GET", base+"/rules/terminal", "", "", ok, `"packageId":"com.hmdm.launcher"`, `"logLevel":3`)
	request("GET", base+"/rules/terminal-copy", "", "", ok, `"data":[]`)

	var ruleCount int
	if err := database.Raw(`SELECT count(*) FROM plugin_devicelog_setting_rule_devices WHERE deviceid = 41`).Row().Scan(&ruleCount); err != nil || ruleCount != 1 {
		t.Fatalf("expected one rule for the device after a repeated request, got %d (%v)", ruleCount, err)
	}
	var pushed int
	if err := database.Raw(`SELECT count(*) FROM pushmessages WHERE deviceid = 41 AND messagetype = 'configUpdated'`).Row().Scan(&pushed); err != nil || pushed == 0 {
		t.Fatalf("expected a configuration refresh for the device, got %d (%v)", pushed, err)
	}

	request("POST", base+"/list/terminal", `[{"timestamp":1750000000001,"packageId":"com.hmdm.launcher","logLevel":3,"message":"Launcher sync succeeded"}]`, "", ok)
	result := request("POST", base+"/private/search", `{"deviceId":41,"deviceFilter":"stale number"}`, "operator", ok, "Launcher sync succeeded", `"totalItemsCount":2`)
	if strings.Contains(result, "other device record") {
		t.Fatal("search by device ID returned logs for another device")
	}

	request("PUT", collection, disable, "operator", ok)
	request("GET", collection, "", "operator", ok, `"enabled":false`, `"collecting":false`)
	request("GET", base+"/rules/terminal", "", "", ok, `"data":[]`)
	request("POST", base+"/private/search", `{"deviceId":41}`, "operator", ok, "Launcher sync succeeded")

	request("PUT", collection, enable, "operator", ok)
	if err := database.Exec("DELETE FROM devices WHERE id = 41").Error; err != nil {
		t.Fatal(err)
	}
	request("GET", base+"/rules/terminal-copy", "", "", ok, `"data":[]`)
}
