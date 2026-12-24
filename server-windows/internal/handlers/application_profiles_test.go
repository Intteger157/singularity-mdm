package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/models"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/testsupport"
	"github.com/gin-gonic/gin"
)

func setupApplicationProfiles(t *testing.T) {
	t.Helper()
	database := testsupport.OpenSchema(t, "it_windows_app_profiles")
	previous := db.DB
	db.DB = database
	t.Cleanup(func() { db.DB = previous })
	if err := database.AutoMigrate(&models.Application{}, &models.ApplicationVersion{}, &models.WindowsConfigProfile{},
		&models.ProfileApp{}, &models.WindowsProfileDevice{}, &models.WindowsProfileGroup{}, &models.WindowsDeviceApp{},
		&models.ProfileFileDeployment{}, &models.DeviceAppStatus{}, &models.DeviceCommandLog{}); err != nil {
		t.Fatal(err)
	}
	if err := database.Exec(`
		CREATE TABLE windows_devices (id int PRIMARY KEY, group_id int, hardware_id text);
		INSERT INTO windows_devices VALUES (10, 5, 'one'), (20, 5, 'two');
		INSERT INTO windows_config_profiles (id,name,is_active) VALUES (1,'Direct',true),(2,'Group',true),(3,'Test',false);
		INSERT INTO windows_profile_devices VALUES (1, 10), (3, 10);
		INSERT INTO windows_profile_groups VALUES (2, 5);
		INSERT INTO windows_applications (id,name) VALUES (1,'App'),(2,'Other');
		INSERT INTO windows_application_versions (id,app_id,version,uploaded_at,updated_at) VALUES
		  (11,1,'v1','2026-01-01','2026-01-01'),(12,1,'v2','2026-02-01','2026-02-01'),(13,2,'other',now(),now());
		INSERT INTO profile_apps VALUES (1,2,13),(3,1,NULL);
		INSERT INTO device_app_statuses (device_id,app_id,status) VALUES (10,1,'Pending'), (20,1,'Pending');
	`).Error; err != nil {
		t.Fatal(err)
	}
}

func TestApplicationProfiles(t *testing.T) {
	setupApplicationProfiles(t)
	database := db.DB
	router := gin.New()
	router.GET("/:id/profiles", (&WindowsHandler{}).GetApplicationProfiles)
	router.PUT("/:id/profiles", (&WindowsHandler{}).UpdateApplicationProfiles)
	request := func(method, items string, want int) string {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, "/1/profiles", strings.NewReader(`{"items":[`+items+`]}`)))
		if w.Code != want {
			t.Fatalf("got %d, want %d: %s", w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	first := `{"profileId":1,"previous":"none","policy":"11"}`
	request(http.MethodPut, first+","+first, 400)
	request(http.MethodPut, first+`,{"profileId":2,"previous":"none","policy":"13"}`, 400)
	request(http.MethodPut, first+`,{"profileId":2,"previous":"none","policy":"12"}`, 204)
	request(http.MethodPut, first, 409)
	body := request(http.MethodGet, "", 200)
	for _, policy := range []string{"11", "12", "latest"} {
		if !strings.Contains(body, `"policy":"`+policy+`"`) {
			t.Fatal(body)
		}
	}
	group := uint(5)
	check := func(deviceID, versionID uint) {
		t.Helper()
		apps, err := loadMergedRequiredApps(models.WindowsDevice{ID: deviceID, GroupID: &group})
		if err != nil {
			t.Fatal(err)
		}
		for _, app := range apps {
			if app.ID == 1 && app.VersionID == versionID {
				return
			}
		}
		t.Fatalf("device %d expected version %d, got %+v", deviceID, versionID, apps)
	}
	check(10, 11)
	check(20, 12)
	ids, err := listDevicesWithAppVersionAssignment(1, 12)
	if err != nil || !slices.Equal(ids, []uint{20}) {
		t.Fatalf("requeue %v: %v", ids, err)
	}
	request(http.MethodPut, `{"profileId":2,"previous":"12","policy":"none"}`, 204)
	var statuses []string
	if err := database.Model(&models.DeviceAppStatus{}).Order("device_id").Pluck("status", &statuses).Error; err != nil || !slices.Equal(statuses, []string{"Pending", "Canceled"}) {
		t.Fatalf("statuses %v: %v", statuses, err)
	}
	request(http.MethodPut, `{"profileId":1,"previous":"11","policy":"latest"}`, 204)
	check(10, 12)
	if ids, err := listAssignedAppIDs(1); err != nil || !slices.Equal(ids, []uint{1, 2}) {
		t.Fatalf("apps %v: %v", ids, err)
	}
}

func TestVersionProfilePlan(t *testing.T) {
	setupApplicationProfiles(t)
	router := gin.New()
	router.POST("/:id/versions", (&WindowsHandler{}).CreateApplicationVersion)
	publish := func(plan string, want int) uint {
		t.Helper()
		w := httptest.NewRecorder()
		body := `{"version":"v3","appType":"url","downloadUrl":"https://example.org/v3.exe"` + plan + "}"
		router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/1/versions", strings.NewReader(body)))
		if w.Code != want {
			t.Fatalf("got %d, want %d: %s", w.Code, want, w.Body.String())
		}
		var version models.ApplicationVersionJSON
		if want == 201 && (json.Unmarshal(w.Body.Bytes(), &version) != nil || version.ID == 0) {
			t.Fatal(w.Body.String())
		}
		return version.ID
	}
	const prefix = `,"profilePlan":{"latestVersionId":12,"items":[`
	const pin = `{"profileId":1,"previous":"none","policy":"new"}`
	const keep = `{"profileId":3,"previous":"latest","policy":"keep"}`
	publish(prefix+pin+`]}`, 409) // Missing floating profile.
	publish(prefix+pin+`,{"profileId":3,"previous":"none","policy":"new"}]}`, 409)
	publish(prefix+pin+`,`+pin+`,`+keep+`]}`, 400)
	publish(prefix+`{"profileId":3,"previous":"latest","policy":"none"}]}`, 400)
	var count int64
	if err := db.DB.Model(&models.ApplicationVersion{}).Count(&count).Error; err != nil || count != 3 {
		t.Fatalf("partial publish: %d versions, %v", count, err)
	}
	plan := prefix + pin + `,` + keep + `,{"profileId":2,"previous":"none","policy":"latest"}]}`
	id := publish(plan, 201)
	publish(plan, 409)
	next := publish("", 201)
	if next == id {
		t.Fatal("expected a separate catalog version")
	}
	for profile, want := range map[uint]uint{1: id, 2: id, 3: 12} {
		var link models.ProfileApp
		if err := db.DB.Where("profile_id = ? AND app_id = 1", profile).First(&link).Error; err != nil {
			t.Fatal(err)
		}
		version, _, err := resolveApplicationVersion(1, link.VersionID)
		if err != nil || version.ID != want {
			t.Fatalf("profile %d got %d want %d: %v", profile, version.ID, want, err)
		}
	}
}

func TestVersionProfileLegacyDefaults(t *testing.T) {
	setupApplicationProfiles(t)
	// A stale console left General on Latest and explicitly selected the test profile.
	if err := db.DB.Exec("INSERT INTO profile_apps VALUES (2,1,NULL)").Error; err != nil {
		t.Fatal(err)
	}
	version := models.ApplicationVersion{AppID: 1, Version: "v3", IsActive: true}
	plan := &versionProfilePlan{LatestVersionID: 12, Items: []applicationProfileChange{
		{ProfileID: 2, Previous: "latest", Policy: "latest"},
		{ProfileID: 3, Previous: "latest", Policy: "new"},
	}}
	if err := publishApplicationVersion(&version, "", plan); err != nil {
		t.Fatal(err)
	}
	if ids, err := listDevicesWithAppVersionAssignment(1, version.ID); err != nil || len(ids) != 0 {
		t.Fatalf("draft leaked to devices %v: %v", ids, err)
	}
	if ids, err := listDevicesWithAppVersionAssignment(1, 12); err != nil || !slices.Equal(ids, []uint{10, 20}) {
		t.Fatalf("general lost its current version: %v, %v", ids, err)
	}
	// An older client without a plan must also leave every configuration on its current version.
	if err := db.DB.Exec("INSERT INTO profile_apps VALUES (1,1,NULL)").Error; err != nil {
		t.Fatal(err)
	}
	catalogOnly := models.ApplicationVersion{AppID: 1, Version: "v4", IsActive: true}
	if err := publishApplicationVersion(&catalogOnly, "", nil); err != nil {
		t.Fatal(err)
	}
	for profile, want := range map[uint]uint{1: version.ID, 2: 12, 3: version.ID} {
		var link models.ProfileApp
		if err := db.DB.Where("profile_id = ? AND app_id = 1", profile).First(&link).Error; err != nil ||
			link.VersionID == nil || *link.VersionID != want {
			t.Fatalf("profile %d must be pinned to %d: %+v, %v", profile, want, link, err)
		}
	}
}

func TestVersionProfileUpload(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPS_UPLOAD_DIR", dir)
	router := gin.New()
	router.POST("/upload", (&WindowsHandler{}).UploadApplication)
	upload := func(plan string, file []byte, want int) {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, buildMultipartUploadRequest(t, map[string]string{
			"appId": "1", "profilePlan": plan, "publisher": "Updated",
		}, "file", "test.msi", file))
		if w.Code != want {
			t.Fatalf("got %d, want %d: %s", w.Code, want, w.Body.String())
		}
	}
	upload("invalid", []byte("test"), 400)
	if path := os.Getenv("HMDM_TEST_INSTALLER_MSI"); path != "" {
		setupApplicationProfiles(t)
		file, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		upload(`{"latestVersionId":12,"items":[]}`, file, 409)
		var app models.Application
		if err := db.DB.First(&app, 1).Error; err != nil || app.Publisher != "" {
			t.Fatalf("publisher not rolled back: %v", err)
		}
		files, err := os.ReadDir(dir)
		if err != nil || len(files) != 0 {
			t.Fatal("failed upload left files", err)
		}
		if err := db.DB.Exec("INSERT INTO profile_apps VALUES (2,1,NULL), (1,1,11)").Error; err != nil {
			t.Fatal(err)
		}
		upload(`{"latestVersionId":12,"items":[{"profileId":2,"previous":"latest","policy":"keep"},{"profileId":3,"previous":"latest","policy":"new"}]}`, file, 200)
		var link models.ProfileApp
		latest, err := latestActiveApplicationVersion(1)
		if err != nil || db.DB.Where("profile_id = 3 AND app_id = 1").First(&link).Error != nil ||
			link.VersionID == nil || *link.VersionID != latest.ID || latest.ID == 12 {
			t.Fatal("uploaded version not pinned", err)
		}
		if ids, err := listDevicesWithAppVersionAssignment(1, latest.ID); err != nil || len(ids) != 0 {
			t.Fatalf("test-only upload reached devices %v: %v", ids, err)
		}
		for device, want := range map[uint]uint{10: 11, 20: 12} {
			ids, err := listDevicesWithAppVersionAssignment(1, want)
			if err != nil || !slices.Equal(ids, []uint{device}) {
				t.Fatalf("version %d expected on %d, got %v: %v", want, device, ids, err)
			}
		}
	}
}

func TestOlderVersionPinAfterSuccess(t *testing.T) {
	now := time.Now()
	if shouldExcludeRequiredApp(models.RequiredApp{ID: 1, UpdatedAt: now.Add(-time.Hour)}, models.DeviceAppStatus{
		Status: models.AppStatusSuccess, AttemptedCatalogUpdatedAt: &now,
	}) {
		t.Fatal("a newer successful revision must not suppress a different pin")
	}
}
