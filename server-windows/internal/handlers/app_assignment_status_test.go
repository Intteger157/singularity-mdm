package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/models"
	"github.com/gin-gonic/gin"
)

func TestCompletedAssignmentsSurviveLateCancel(t *testing.T) {
	setupApplicationProfiles(t)
	if err := db.DB.Exec("UPDATE windows_devices SET group_id=NULL WHERE id=20; INSERT INTO windows_device_apps (device_id,app_id,version_id) VALUES (20,1,12)").Error; err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.GET("/:hardwareId", (&WindowsHandler{}).GetDeviceEffectiveConfig)
	pin := uint(12)
	version, _, err := resolveApplicationVersion(1, &pin)
	if err != nil {
		t.Fatal(err)
	}
	revision := version.UpdatedAt
	for _, status := range []string{"Success", "Skipped"} {
		if err := upsertDeviceAppStatus(20, 1, status, "initial", &revision); err != nil {
			t.Fatal(err)
		}
		if err := upsertDeviceAppStatus(20, 1, "Canceled", "late", nil); err != nil {
			t.Fatal(err)
		}
		var row models.DeviceAppStatus
		if err := db.DB.Where("device_id = 20 AND app_id = 1").First(&row).Error; err != nil || row.Status != status || row.ErrorMessage != "initial" {
			t.Fatalf("%+v %v", row, err)
		}
		for _, force := range []bool{false, true} {
			wantQueued := 0
			url := "/two"
			if force {
				url += "?force=true"
				wantQueued = 1
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, url, nil))
			var got models.EffectiveConfigResponse
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || !slices.Equal(got.AssignedAppIDs, []uint{1}) || len(got.RequiredApps) != wantQueued {
				t.Fatalf("force %v: %d %s", force, w.Code, w.Body.String())
			}
		}
	}
	if err := upsertDeviceAppStatusPending(20, 1); err != nil {
		t.Fatal(err)
	}
	if err := upsertDeviceAppStatus(20, 1, "Canceled", "removed", &revision); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := db.DB.Model(&models.DeviceAppStatus{}).Where("device_id=20 AND app_id=1").Pluck("status", &status).Error; err != nil || status != "Canceled" {
		t.Fatalf("real cancellation %q %v", status, err)
	}
}

func TestDeploymentInventoryKeepsLastAttemptSeparate(t *testing.T) {
	setupApplicationProfiles(t)
	if err := upsertDeviceAppStatus(20, 1, "Canceled", "late", nil); err != nil {
		t.Fatal(err)
	}
	device := models.WindowsDevice{ID: 20, InstalledSoftware: json.RawMessage(`[{"name":"7-Zip 26.04 (x64)","version":"26.04"},{"name":"Google Chrome","version":"159.0"},{"name":"Other Helper","version":"1"},{"name":"Agent","version":"1.0.32.0"}]`)}
	apps := []models.RequiredApp{{ID: 1, Name: "7-Zip", Version: "26.04"}, {ID: 2, Name: "Google Chrome", Version: "151"}, {ID: 3, Name: "Other", Version: "1"}, {ID: 4, Name: "Agent", Version: "1.0.33"}}
	items, err := buildDeviceAppStatusList(device, apps)
	if err != nil || len(items) != 4 || items[0].Status != "Canceled" || items[0].InventoryStatus != "current" || items[1].InventoryStatus != "newer" || items[1].InstalledVersion != "159.0" || items[2].InventoryStatus != "" || items[3].InventoryStatus != "older" {
		t.Fatalf("%+v %v", items, err)
	}
}
