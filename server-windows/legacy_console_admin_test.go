package main

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/handlers"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/testsupport"
	"gorm.io/gorm"
)

const inventoryTestSecret = "legacy-inventory-test-signature"

var adminRouteCases = []struct {
	method, path, body, account, expected string
	public                                bool
}{
	{"GET", "/rest/private/customers/search", "", "admin", "Tenant Two", false},
	{"GET", "/rest/private/customers/search/Tenant", "", "admin", "Tenant Two", false},
	{"POST", "/rest/private/customers/search", "{\"currentPage\":1,\"pageSize\":10,\"searchValue\":\"Tenant\"}", "admin", "\"totalItemsCount\":2", false},
	{"GET", "/rest/private/customers/2/edit", "", "admin", "Tenant Two", false},
	{"GET", "/rest/private/users/2", "", "operator", "operator", false},
	{"GET", "/rest/private/users/all", "", "operator", "viewer", false},
	{"GET", "/rest/private/users/superadmin/all/2", "", "admin", "operator", false},
	{"GET", "/rest/private/settings", "", "operator", "SMALL", false},
	{"POST", "/rest/private/settings/design", "{\"iconSize\":\"LARGE\",\"desktopHeader\":\"DEVICE_ID\",\"textColor\":\"#abcdef\"}", "operator", "", false},
	{"POST", "/rest/private/settings/lang", "{\"useDefaultLanguage\":false,\"language\":\"ru\"}", "operator", "", false},
	{"POST", "/rest/private/settings/misc", "{\"createNewDevices\":true,\"newDeviceConfigurationId\":11,\"newDeviceGroupId\":31,\"customPropertyName1\":\"Asset\"}", "operator", "", false},
	{"POST", "/rest/private/settings/userRoles/common", "[{\"roleId\":3,\"columnDisplayedDeviceModel\":true}]", "operator", "", false},
	{"PUT", "/rest/private/groups", "{\"name\":\"New group\"}", "operator", "", false},
	{"DELETE", "/rest/private/groups/32", "", "operator", "", false},
	{"PUT", "/rest/private/icons", "{\"name\":\"Tenant icon\",\"fileId\":51}", "operator", "Tenant icon", false},
	{"DELETE", "/rest/private/icons/62", "", "operator", "", false},
	{"PUT", "/rest/private/applications/validatePkg", "{\"name\":\"New App\",\"pkg\":\"com.example.app\"}", "operator", "App", false},
	{"GET", "/rest/private/web-ui-files/search", "", "operator", "payload.txt", false},
	{"GET", "/rest/private/web-ui-files/search/payload", "", "operator", "payload.txt", false},
	{"GET", "/rest/private/web-ui-files/apps/https%253A%252F%252Fexample.test%252Fapp.apk", "", "operator", "com.example.app", false},
	{"GET", "/rest/private/web-ui-files/configurations/51", "", "operator", "\"upload\":true", false},
	{"GET", "/rest/private/web-ui-files/limit", "", "operator", "\"sizeLimit\":5", false},
	{"GET", "/rest/private/devices/41/applicationSettings", "", "operator", "previous-mode", false},
	{"POST", "/rest/private/devices/41/applicationSettings", "[{\"applicationId\":10,\"name\":\"mode\",\"type\":\"STRING\",\"value\":\"locked\",\"lastUpdate\":1,\"readonly\":true}]", "operator", "", false},
	{"POST", "/rest/private/devices/41/description", "Updated description", "operator", "", false},
	{"GET", "/rest/plugin/main/private/active", "", "operator", "push", false},
	{"GET", "/rest/plugin/main/private/available", "", "operator", "messaging", false},
	{"POST", "/rest/plugin/main/private/disabled", "[9]", "operator", "", false},
	{"GET", "/rest/plugin/main/public/registered", "", "", "audit", true},
	{"POST", "/rest/plugins/audit/private/log/search", "{}", "operator", "plugin.audit.action.update.design", false},
	{"DELETE", "/rest/plugins/messaging/71", "", "operator", "", false},
	{"GET", "/rest/plugins/messaging/private/purge/1", "", "operator", "", false},
	{"POST", "/rest/plugins/messaging/private/search", "{}", "operator", "hello", false},
	{"DELETE", "/rest/plugins/push/private/81", "", "operator", "", false},
	{"GET", "/rest/plugins/push/private/purge/1", "", "operator", "", false},
	{"POST", "/rest/plugins/push/private/search", "{}", "operator", "configUpdated", false},
	{"POST", "/rest/plugins/push/private/searchTasks", "{}", "operator", "\"scope\":\"all\"", false},
	{"PUT", "/rest/plugins/push/private/task", "{\"scope\":\"device\",\"deviceNumber\":\"terminal\",\"messageType\":\"configUpdated\",\"min\":\"*/15\",\"hour\":\"*\",\"day\":\"*\",\"weekday\":\"1\",\"month\":\"12\"}", "operator", "", false},
	{"DELETE", "/rest/plugins/push/private/task/91", "", "operator", "", false},
	{"GET", "/rest/plugins/deviceinventory/private/terminal", "", "operator", "\"pkg\":\"before\"", false},
	{"POST", "/rest/plugins/deviceinventory/public/upload", "__inventoryPayload", "", "", true},
	{"GET", "/rest/plugins/devicelocation/private/terminal", "", "operator", "\"lat\":55.7", false},
	{"GET", "/rest/plugins/devicelog/devicelog-plugin-settings/private", "", "operator", "\"logsPreservePeriod\":30", false},
	{"PUT", "/rest/plugins/devicelog/devicelog-plugin-settings/private", "{\"id\":1,\"logsPreservePeriod\":15}", "operator", "", false},
	{"POST", "/rest/plugins/devicelog/log/private/search", "{\"severity\":4}", "operator", "log,message", false},
	{"POST", "/rest/plugins/devicelog/log/private/search/export", "{}", "operator", "terminal,", false},
	{"GET", "/rest/plugins/deviceinfo/deviceinfo/private/terminal", "", "operator", "\"versionRequired\":\"1.0\"", false},
	{"GET", "/rest/plugins/deviceinfo/deviceinfo/private/search/device?filter=term&limit=5", "", "operator", "\"name\":\"terminal\"", false},
	{"POST", "/rest/plugins/deviceinfo/deviceinfo/private/search/dynamic", "{\"deviceNumber\":\"terminal\",\"useFixedInterval\":false}", "operator", "\"deviceBatteryLevel\":42", false},
	{"POST", "/rest/plugins/deviceinfo/deviceinfo/private/export", "{\"deviceNumber\":\"terminal\",\"useFixedInterval\":false,\"locale\":\"ru_RU\",\"fields\":[\"deviceBatteryLevel\",\"wifiState\"]}", "operator", "Время,Заряд батареи,Статус соединения", false},
}

func TestLegacyConsoleAdminRoutesOptIn(t *testing.T) {
	t.Setenv("GO_LEGACY_CONSOLE_ADMIN_ENABLED", "false")
	t.Setenv("GO_CONSOLE_LOGIN_ENABLED", "true")
	t.Setenv("GO_LEGACY_CONSOLE_LOOKUPS_ENABLED", "true")
	t.Setenv("GO_LEGACY_CONSOLE_CATALOG_ENABLED", "true")
	t.Setenv("GO_ANDROID_CONSOLE_PLUGINS_ENABLED", "true")
	t.Setenv("GO_LEGACY_CONSOLE_ALLOWED_IPS", "192.0.2.2")
	t.Setenv("GO_LEGACY_DEVICE_ALLOWED_IPS", "192.0.2.2")
	t.Setenv("GO_LEGACY_TRUSTED_PROXIES", "")
	disabled := newTestRouter(t)
	t.Setenv("GO_LEGACY_CONSOLE_ADMIN_ENABLED", "true")
	enabled := gin.New()
	registerRoutes(enabled, handlers.NewWindowsHandler(), catalogSecret, nil)
	for _, test := range adminRouteCases {
		closed := catalogRequest(t, disabled, test.method, test.path, "", "", "192.0.2.2")
		if closed.Code != http.StatusNotFound {
			t.Errorf("%s %s disabled: got %d", test.method, test.path, closed.Code)
		}
		blocked := catalogRequest(t, enabled, test.method, test.path, "", test.account, "192.0.2.3")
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

func createLegacyConsoleAdminFixture(t *testing.T, database *gorm.DB) {
	t.Helper()
	exec := func(statement string) {
		t.Helper()
		if err := database.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	exec(`
	CREATE TABLE customers (id int PRIMARY KEY, name text, description text, master bool NOT NULL, filesdir text,
		accounttype int, expirytime bigint, devicelimit int, sizelimit int, customerstatus text, signuptoken text);
	CREATE TABLE userroles (id int PRIMARY KEY, name text, superadmin bool NOT NULL);
	CREATE TABLE permissions (id serial PRIMARY KEY, name text, superadmin bool NOT NULL DEFAULT false);
	CREATE TABLE userrolepermissions (roleid int, permissionid int, PRIMARY KEY (roleid, permissionid));
	CREATE TABLE users (id int PRIMARY KEY, login text, name text, email text, customerid int, userroleid int,
		authtoken text, password text, passwordreset bool NOT NULL DEFAULT false, allconfigavailable bool NOT NULL DEFAULT false,
		alldevicesavailable bool NOT NULL DEFAULT false, twofactoraccepted bool NOT NULL DEFAULT false, lastloginfail bigint);
	CREATE TABLE userconfigurationaccess (userid int, configurationid int);
	CREATE TABLE userdevicegroupsaccess (userid int, groupid int);
	CREATE TABLE groups (id serial PRIMARY KEY, name text, customerid int);
	CREATE TABLE configurations (id int PRIMARY KEY, name text, customerid int);
	CREATE TABLE devices (id int PRIMARY KEY, customerid int, configurationid int, number text, oldnumber text,
		description text, imei text, phone text, info text, infojson jsonb, imeiupdatets bigint, lastupdate bigint);
	CREATE TABLE devicegroups (deviceid int, groupid int);
	CREATE TABLE deviceapplicationsettings (id serial PRIMARY KEY, extrefid int, applicationid int, name text, type text,
		value text, comment text, readonly bool, lastupdate bigint, variable bool);
	CREATE TABLE applications (id int PRIMARY KEY, name text, pkg text, customerid int, latestversion int, type text, system bool);
	CREATE TABLE applicationversions (id int PRIMARY KEY, applicationid int, version text, versioncode int, url text,
		split bool, urlarmeabi text, urlarm64 text);
	CREATE TABLE configurationapplications (id int PRIMARY KEY, configurationid int, applicationversionid int, remove bool);
	CREATE TABLE configurationfiles (id int PRIMARY KEY, configurationid int, fileid int);
	CREATE TABLE uploadedfiles (id int PRIMARY KEY, customerid int, filepath text, description text, uploadtime bigint,
		devicepath text, external bool NOT NULL DEFAULT false, externalurl text, replacevariables bool NOT NULL DEFAULT false);
	CREATE TABLE icons (id serial PRIMARY KEY, customerid int, name text, fileid int);
	CREATE TABLE settings (
		id serial PRIMARY KEY, customerid int UNIQUE, backgroundcolor text, textcolor text, backgroundimageurl text,
		iconsize text NOT NULL DEFAULT 'SMALL', desktopheader text NOT NULL DEFAULT 'NO_HEADER', desktopheadertemplate text,
		usedefaultlanguage bool NOT NULL DEFAULT true, language text, createnewdevices bool, newdevicegroupid int, newdeviceconfigurationid int,
		phonenumberformat text, custompropertyname1 text, custompropertyname2 text, custompropertyname3 text,
		custommultiline1 bool, custommultiline2 bool, custommultiline3 bool, customsend1 bool, customsend2 bool, customsend3 bool,
		senddescription bool, passwordreset bool, passwordlength int, passwordstrength int, twofactor bool, idlelogout int
	);
	CREATE TABLE userrolesettings (
		id serial PRIMARY KEY, customerid int, roleid int, UNIQUE (customerid, roleid),
		columndisplayeddevicestatus bool, columndisplayeddevicedate bool, columndisplayeddevicenumber bool,
		columndisplayeddevicemodel bool, columndisplayeddevicepermissionsstatus bool, columndisplayeddeviceappinstallstatus bool,
		columndisplayeddevicefilesstatus bool, columndisplayeddeviceconfiguration bool, columndisplayeddeviceimei bool,
		columndisplayeddevicephone bool, columndisplayeddevicedesc bool, columndisplayeddevicegroup bool,
		columndisplayedlauncherversion bool, columndisplayedbatterylevel bool, columndisplayeddefaultlauncher bool,
		columndisplayedmdmmode bool, columndisplayedkioskmode bool, columndisplayedandroidversion bool, columndisplayedenrollmentdate bool,
		columndisplayedserial bool, columndisplayedpublicip bool, columndisplayedcustom1 bool, columndisplayedcustom2 bool, columndisplayedcustom3 bool
	);
	INSERT INTO customers (id,name,master,filesdir,accounttype,devicelimit,sizelimit,signuptoken) VALUES
		(1, 'Default', true, null, 3, 0, 0, null), (2, 'Tenant Two', false, 'tenant', 1, 25, 5, 'signup-secret'),
		(3, 'Tenant Three', false, 'other', 1, 30, 7, null);
	INSERT INTO userroles VALUES (1,'Super Admin',true),(3,'Operator',false),(4,'Viewer',false);
	INSERT INTO permissions(name) VALUES ('settings'), ('files'), ('edit_device_desc'), ('plugins_customer_access_management'),
		('plugin_audit_access'), ('plugin_messaging_delete'), ('plugin_push_delete'), ('plugin_deviceinventory_access'),
		('plugin_devicelocation_access'), ('plugin_devicelog_access'), ('plugin_deviceinfo_access');
	INSERT INTO userrolepermissions SELECT 3,id FROM permissions;
	INSERT INTO users (id,login,name,email,customerid,userroleid,authtoken,password,allconfigavailable,alldevicesavailable) VALUES
		(1,'admin','Admin',null,1,1,'admin-token','stored-password',true,true),
		(2,'operator','Operator','op@example.test',2,3,'operator-token','stored-password',false,false),
		(3,'outsider','Outsider',null,3,3,'outsider-token','stored-password',true,true),
		(4,'viewer','Viewer',null,2,4,'viewer-token','stored-password',false,false);
	INSERT INTO configurations VALUES (11,'Assigned',2),(12,'Hidden',2),(13,'Other tenant',3);
	INSERT INTO groups VALUES (31,'Allowed group',2),(32,'Unused group',2),(33,'Other group',3);
	INSERT INTO userconfigurationaccess VALUES (2,11),(2,13);
	INSERT INTO userdevicegroupsaccess VALUES (2,31),(2,32);
	INSERT INTO devices (id,customerid,configurationid,number,oldnumber,imei,infojson,lastupdate) VALUES
		(41,2,11,'terminal','retired','123','{"model":"Device model","permissions":[true,false,false,false],"applications":[{"pkg":"com.example.app","version":"0.9"}]}',100),
		(42,3,13,'outside',null,'456','{}',100);
	INSERT INTO devicegroups VALUES (41,31),(42,33);
	INSERT INTO applications VALUES (10,'App','com.example.app',2,101,'app',false),(20,'Outside','com.example.outside',3,201,'app',false);
	INSERT INTO applicationversions VALUES (101,10,'1.0',100,'https://example.test/app.apk',false,null,null),
		(201,20,'1.0',100,null,false,null,null);
	INSERT INTO configurationapplications VALUES (1,11,101,false);
	INSERT INTO deviceapplicationsettings (extrefid,applicationid,name,type,value) VALUES
		(41,10,'previous-mode','STRING','open'),(42,20,'outside','STRING','open');
	INSERT INTO uploadedfiles (id,customerid,filepath,description) VALUES
		(51,2,'payload.txt','Test attachment'),(52,3,'outside.txt','Other attachment');
	INSERT INTO configurationfiles VALUES (1,11,51);
	INSERT INTO icons VALUES (62,2,'Unused icon',51);
	`)
	for _, path := range []string{
		"testdata/liquibase/plugin.changelog.xml",
		"testdata/liquibase/audit.changelog.xml",
		"testdata/liquibase/messaging.changelog.xml",
		"testdata/liquibase/push.changelog.xml",
		"testdata/liquibase/deviceinventory.changelog.xml",
		"testdata/liquibase/devicelocation.changelog.xml",
		"testdata/liquibase/devicelog.postgres.changelog.xml",
		"testdata/liquibase/deviceinfo.changelog.xml",
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var changelog struct {
			Changes []struct {
				SQL []string `xml:"sql"`
			} `xml:"changeSet"`
		}
		if err := xml.Unmarshal(data, &changelog); err != nil {
			t.Fatal(err)
		}
		for _, change := range changelog.Changes {
			for _, sql := range change.SQL {
				for _, statement := range strings.Split(sql, ";") {
					statement = strings.TrimSpace(statement)
					if strings.HasPrefix(statement, "CREATE TABLE ") || strings.HasPrefix(statement, "ALTER TABLE ") {
						exec(statement)
					}
				}
			}
		}
	}
	exec(`
	INSERT INTO plugins (id,identifier,name,disabled) VALUES
		(1,'audit','Audit',false),(2,'messaging','Messaging',false),(3,'push','Push',false),
		(4,'deviceinfo','Info',false),(5,'devicelog','Log',false),(6,'devicelocation','Location',false),
		(7,'deviceinventory','Inventory',false),(8,'disabled-test-plugin','Disabled test',true),
		(9,'hidden-test-plugin','Hidden test',false);
	INSERT INTO plugin_messaging_messages (id, customerid,deviceid,ts,message,status) VALUES
		(71,2,41,1,'delete',0),(72,2,41,9000000000000,'hello',1),(73,2,41,1,'old',1),(74,3,42,1,'private',0);
	INSERT INTO plugin_push_messages (id,customerid,deviceid,ts,messagetype,payload) VALUES
		(81,2,41,1,'delete',null),(82,2,41,9000000000000,'configUpdated',null),(83,2,41,1,'old',null),(84,3,42,1,'private',null);
	INSERT INTO plugin_push_schedule (id,customerid,scope,messagetype) VALUES (91,2,'all','existing');
	INSERT INTO plugin_deviceinventory (customerid,deviceid,lastupdate,apps) VALUES (2,41,50000,'[{"pkg":"before"}]');
	INSERT INTO plugin_devicelocation_latest (customerid,deviceid,lat,lon,ts,source) VALUES (2,41,55.7,37.6,10000,'gps');
	INSERT INTO plugin_devicelocation_history (customerid,deviceid,lat,lon,ts,source) VALUES (2,41,55.7,37.6,10000,'gps');
	INSERT INTO plugin_devicelog_log (customerid,deviceid,applicationid,createtime,severity,severityorder,message) VALUES
		(2,41,10,1700000000000,'INFO',4,'log,message'),(3,42,20,1700000000000,'INFO',4,'private');
	INSERT INTO plugin_deviceinfo_deviceparams (id,deviceid,customerid,ts) VALUES (1,41,2,1700000000000);
	INSERT INTO plugin_deviceinfo_deviceparams_device (recordid,batterylevel) VALUES (1,42);
	INSERT INTO plugin_deviceinfo_deviceparams_wifi (recordid,state) VALUES (1,'connected');
	`)
}

func TestLegacyConsoleAdminPostgres(t *testing.T) {
	database := testsupport.OpenSchema(t, "it_legacy_console_admin")
	original := db.DB
	db.DB = database
	t.Cleanup(func() { db.DB = original })
	createLegacyConsoleAdminFixture(t, database)

	directory := t.TempDir()
	if err := os.Mkdir(filepath.Join(directory, "tenant"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "tenant", "payload.txt"), []byte("payload"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GO_LEGACY_CONSOLE_ADMIN_ENABLED", "true")
	t.Setenv("GO_ANDROID_HASH_SECRET", inventoryTestSecret)
	t.Setenv("GO_ANDROID_FILES_DIR", directory)
	t.Setenv("GO_ANDROID_BASE_URL", "https://example.test")
	t.Setenv("GO_LEGACY_CONSOLE_ALLOWED_IPS", "")
	t.Setenv("GO_LEGACY_DEVICE_ALLOWED_IPS", "")
	router := gin.New()
	registerRoutes(router, handlers.NewWindowsHandler(), catalogSecret, nil)

	sum := md5.Sum([]byte("retired" + inventoryTestSecret))
	inventory := fmt.Sprintf(`{"deviceId":"retired","hash":"%s","applications":[{"pkg":"com.example.installed","version":"2"}]}`, hex.EncodeToString(sum[:]))
	for _, test := range adminRouteCases {
		t.Run(test.method+" "+test.path, func(t *testing.T) {
			body := test.body
			if body == "__inventoryPayload" {
				body = inventory
			}
			response := catalogRequest(t, router, test.method, test.path, body, test.account, "192.0.2.2")
			if response.Code != http.StatusOK {
				t.Fatalf("status %d: %s", response.Code, response.Body)
			}
			content := response.Body.String()
			if !strings.HasSuffix(test.path, "/export") {
				var envelope struct{ Status string }
				if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil || envelope.Status != "OK" {
					t.Fatalf("response %s", content)
				}
			}
			if !strings.Contains(content, test.expected) {
				t.Fatalf("response %s does not contain %q", content, test.expected)
			}
			for _, secret := range []string{"operator-token", "viewer-token", "admin-token", "stored-password", "signup-secret"} {
				if strings.Contains(content, secret) {
					t.Fatalf("response exposes an authentication secret: %s", content)
				}
			}
		})
	}

	for _, test := range []struct{ method, path, body, account, expected string }{
		{"GET", "/rest/private/customers/3/edit", "", "operator", "error.permission.denied"},
		{"GET", "/rest/private/users/3", "", "operator", "error.notfound.object"},
		{"GET", "/rest/private/users/all", "", "viewer", "error.permission.denied"},
		{"GET", "/rest/private/web-ui-files/search", "", "viewer", "error.permission.denied"},
		{"PUT", "/rest/private/icons", `{"name":"Cross tenant","fileId":52}`, "operator", "error.permission.denied"},
		{"DELETE", "/rest/private/groups/31", "", "operator", "error.notempty.group"},
		{"POST", "/rest/private/devices/42/applicationSettings", "[]", "operator", "error.permission.denied"},
		{"GET", "/rest/plugins/deviceinventory/private/outside", "", "operator", "error.notfound.device"},
		{"POST", "/rest/plugins/deviceinventory/public/upload", `{"deviceId":"terminal","hash":"incorrect"}`, "", "Invalid hash"},
		{"GET", "/rest/plugins/deviceinventory/private/terminal", "", "operator", "com.example.installed"},
		{"GET", "/rest/plugin/main/private/active", "", "operator", "hidden-test-plugin"},
		{"GET", "/rest/plugin/main/private/available", "", "operator", "audit"},
		{"POST", "/rest/plugins/devicelog/log/private/search", "{}", "viewer", "error.permission.denied"},
	} {
		response := catalogRequest(t, router, test.method, test.path, test.body, test.account, "192.0.2.2")
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), test.expected) {
			t.Errorf("%s %s returned %d %s, expected %q", test.method, test.path, response.Code, response.Body, test.expected)
		}
	}
	for _, query := range []string{
		`SELECT iconSize = 'LARGE' AND desktopHeader = 'DEVICE_ID' AND language = 'ru'
			AND NOT useDefaultLanguage AND newDeviceGroupId = 31 AND newDeviceConfigurationId = 11 AND customPropertyName1 = 'Asset'
			FROM settings WHERE customerid=2`,
		`SELECT columndisplayeddevicemodel FROM userrolesettings WHERE customerid=2 AND roleid=3`,
		`SELECT EXISTS (SELECT 1 FROM groups g JOIN userdevicegroupsaccess uga ON uga.groupid=g.id
			WHERE g.name='New group' AND g.customerid=2 AND uga.userid=2) AND NOT EXISTS (SELECT 1 FROM groups WHERE id=32)`,
		`SELECT EXISTS (SELECT 1 FROM icons WHERE customerid=2 AND name='Tenant icon') AND NOT EXISTS (SELECT 1 FROM icons WHERE id=62)`,
		`SELECT NOT EXISTS (SELECT 1 FROM plugin_messaging_messages WHERE id=71 OR id=73)
			AND EXISTS (SELECT 1 FROM plugin_messaging_messages WHERE id=74)`,
		`SELECT NOT EXISTS (SELECT 1 FROM plugin_push_messages WHERE id=81 OR id=83)
			AND EXISTS (SELECT 1 FROM plugin_push_messages WHERE id=84)`,
		`SELECT EXISTS (SELECT 1 FROM plugin_push_schedule WHERE customerid=2 AND deviceid=41
			AND minbit::text=repeat('1'||repeat('0',14),4)
			AND weekdaybit::text='1000000' AND monthbit::text='000000000001')`,
		`SELECT EXISTS (SELECT 1 FROM deviceapplicationsettings WHERE extrefid=41 AND name='mode' AND value='locked' AND readonly)
			AND EXISTS (SELECT 1 FROM deviceapplicationsettings WHERE extrefid=42 AND name='outside')`,
		`SELECT description = 'Updated description' FROM devices WHERE id=41`,
		`SELECT logsPreservePeriod=15 FROM plugin_devicelog_settings WHERE id=1 AND customerid=2`,
		`SELECT EXISTS (SELECT 1 FROM pluginsdisabled WHERE customerid=2 AND pluginid=9)
			AND EXISTS (SELECT 1 FROM plugin_audit_log WHERE customerid=2 AND userid=2 AND errorcode=0 AND ipaddress='192.0.2.2')`,
	} {
		var ok bool
		if err := database.Raw(query).Row().Scan(&ok); err != nil || !ok {
			t.Errorf("database assertion failed: %s, error %v", query, err)
		}
	}

	t.Run("Android enrollment and console policy are independent", func(t *testing.T) {
		const enrollmentPath = "/rest/private/settings/android-enrollment"
		const securityPath = "/rest/private/settings/security"
		for _, test := range []struct{ path, body, account, expected string }{
			{enrollmentPath, `{"createNewDevices":true,"newDeviceConfigurationId":11,"newDeviceGroupId":31,"language":"ru_RU"}`, "operator", "OK"},
			{securityPath, `{"passwordReset":true}`, "operator", "OK"},
			{securityPath, `{"passwordReset":false}`, "viewer", "error.permission.denied"},
			{securityPath, `{}`, "operator", "error.params.missing"},
			{enrollmentPath, `{"createNewDevices":false,"language":"invalid"}`, "operator", "error.params.missing"},
			{enrollmentPath, `{}`, "operator", "error.params.missing"},
		} {
			response := catalogRequest(t, router, http.MethodPost, test.path, test.body, test.account, "192.0.2.2")
			if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), test.expected) {
				t.Fatalf("%s returned %d %s, expected %q", test.path, response.Code, response.Body, test.expected)
			}
		}
		var preserved bool
		err := database.Raw(`SELECT passwordreset AND language = 'ru_RU' AND NOT usedefaultlanguage AND createnewdevices
			AND newdeviceconfigurationid = 11 AND newdevicegroupid = 31 AND custompropertyname1 = 'Asset'
			AND iconsize = 'LARGE' FROM settings WHERE customerid = 2`).Row().Scan(&preserved)
		if err != nil || !preserved {
			t.Fatalf("expected isolated setting changes: preserved=%v, error=%v", preserved, err)
		}

		response := catalogRequest(t, router, http.MethodPost, enrollmentPath,
			`{"createNewDevices":true,"newDeviceConfigurationId":11,"newDeviceGroupId":31,"language":""}`, "operator", "192.0.2.2")
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"status":"OK"`) {
			t.Fatalf("clear language returned %d %s", response.Code, response.Body)
		}
		err = database.Raw(`SELECT usedefaultlanguage AND language IS NULL AND passwordreset
			FROM settings WHERE customerid = 2`).Row().Scan(&preserved)
		if err != nil || !preserved {
			t.Fatalf("expected device default language: preserved=%v, error=%v", preserved, err)
		}
	})
}
