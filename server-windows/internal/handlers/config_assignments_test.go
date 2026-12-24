package handlers

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/models"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/testsupport"
	"github.com/gin-gonic/gin"
)

func TestReplaceOtherDirectProfiles(t *testing.T) {
	database := testsupport.OpenSchema(t, "it_windows_direct_assignments")
	previous := db.DB
	db.DB = database
	t.Cleanup(func() { db.DB = previous })
	if err := database.Exec(`
		CREATE TABLE windows_devices (id int PRIMARY KEY);
		CREATE TABLE windows_device_groups (id int PRIMARY KEY);
		CREATE TABLE windows_config_profiles (id int PRIMARY KEY, name text, is_active bool);
		CREATE TABLE windows_profile_devices (profile_id int, device_id int, PRIMARY KEY (profile_id, device_id));
		CREATE TABLE windows_profile_groups (profile_id int, group_id int, PRIMARY KEY (profile_id, group_id));
		INSERT INTO windows_devices VALUES (10), (20);
		INSERT INTO windows_device_groups VALUES (5);
		INSERT INTO windows_config_profiles VALUES (1, 'General', true), (2, 'Pilot', true), (3, 'Draft', false);
		INSERT INTO windows_profile_devices VALUES (1, 10), (1, 20), (3, 10);
		INSERT INTO windows_profile_groups VALUES (1, 5);
	`).Error; err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.POST("/:id/assign", (&WindowsHandler{}).AssignConfigProfile)
	assign := func(id, body string, want int) {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/"+id+"/assign", strings.NewReader(body)))
		if w.Code != want {
			t.Fatalf("assignment returned %d: %s", w.Code, w.Body.String())
		}
	}
	check := func(device uint, want ...uint) {
		t.Helper()
		got, err := listDeviceDirectProfileIDs(device)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("device %d profiles = %v, want %v, err=%v", device, got, want, err)
		}
	}
	assign("2", `{"deviceIds":[10]}`, http.StatusOK)
	check(10, 1, 2, 3)
	var device models.WindowsDeviceJSON
	applyDeviceConfiguration(&device, 10, nil, lookupDirectDeviceProfiles([]uint{10}), nil)
	if device.ConfigurationID != 2 || !slices.Equal(device.DirectProfiles, []models.DeviceProfile{{ID: 1, Name: "General"}, {ID: 2, Name: "Pilot"}}) {
		t.Fatalf("visible profiles = %+v, primary = %d", device.DirectProfiles, device.ConfigurationID)
	}
	const replace = `{"deviceIds":[10],"replaceOtherDirectProfiles":true}`
	assign("3", replace, http.StatusBadRequest)
	check(10, 1, 2, 3)
	assign("2", `{"deviceIds":[10,99],"replaceOtherDirectProfiles":true}`, http.StatusBadRequest)
	check(10, 1, 2, 3)
	assign("2", replace, http.StatusOK)
	check(10, 2, 3)
	check(20, 1)
	if groups, err := listAssignedGroupIDs(1); err != nil || !slices.Equal(groups, []uint{5}) {
		t.Fatalf("group assignments changed: %v, %v", groups, err)
	}
}

func TestNormalizeAssignmentTargetIDsDropsZeroAndDuplicates(t *testing.T) {
	t.Parallel()

	got := normalizeAssignmentTargetIDs([]uint{0, 5, 5, 0, 9})
	if len(got) != 2 || got[0] != 5 || got[1] != 9 {
		t.Fatalf("unexpected normalized ids: %#v", got)
	}
}

func TestValidateAssignmentTargetsAllowsEmptyAfterNormalization(t *testing.T) {
	t.Parallel()

	if err := validateAssignmentTargets([]uint{0, 0}, nil); err != nil {
		t.Fatalf("expected empty assignments to pass, got %v", err)
	}
}
