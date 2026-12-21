package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/models"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/testsupport"
)

func TestRegenerateEnrollmentSecret(t *testing.T) {
	t.Setenv("ALLOW_SHARED_WINDOWS_ENROLLMENT_TOKEN", "true")
	database := testsupport.OpenSchema(t, "it_regenerate_enrollment")
	if err := database.AutoMigrate(&models.WindowsEnrollmentToken{}, &models.WindowsAgentInstaller{}); err != nil {
		t.Fatal(err)
	}
	old := db.DB
	db.DB = database
	t.Cleanup(func() { db.DB = old })
	h := &WindowsHandler{}
	router := gin.New()
	router.GET("/setup", h.GetEnrollmentSetup)
	router.POST("/regenerate", h.RegenerateEnrollmentSecret)

	call := func(secret string, want int) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "https://mdm.example.com/setup", nil)
		if secret != "" {
			body, _ := json.Marshal(gin.H{"currentSecret": secret})
			req = httptest.NewRequest(http.MethodPost, "https://mdm.example.com/regenerate", strings.NewReader(string(body)))
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != want || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected status or cache policy, got %d want %d", rec.Code, want)
		}
		if want != http.StatusOK {
			return ""
		}
		var result models.EnrollmentSetupResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if !isOrgEnrollmentToken(result.OrgEnrollmentSecret) ||
			result.BuildCommand != `.\build-agent.ps1 -Release -ServerUrl "https://mdm.example.com"` {
			t.Fatal("expected organization secret and token-free release command")
		}
		return result.OrgEnrollmentSecret
	}
	first := call("", 200)
	if first != call("", 200) {
		t.Fatal("reading setup replaced the organization secret")
	}
	for _, token := range []string{"win-enroll-invitation", "win-enroll-org-duplicate"} {
		if err := database.Create(&models.WindowsEnrollmentToken{Token: token}).Error; err != nil {
			t.Fatal(err)
		}
	}
	call("win-enroll-invitation", 400)
	next := call(first, 200)
	call(first, 409)
	if first == next || call("", 200) != next {
		t.Fatal("rotation did not persist or stale confirmation changed the secret")
	}
	var rows []models.WindowsEnrollmentToken
	if err := database.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Token != "win-enroll-invitation" || rows[1].Token != next {
		t.Fatal("expected only the original invitation and the new organization token")
	}
	if err := database.Exec("ALTER TABLE windows_enrollment_tokens ADD CONSTRAINT block_generation CHECK (false) NOT VALID").Error; err != nil {
		t.Fatal(err)
	}
	call(next, 500)
	if call("", 200) != next {
		t.Fatal("failed generation did not roll back")
	}
}
