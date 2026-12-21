package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/middleware"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/models"
)

func setRelayTestDevice(c *gin.Context) {
	c.Set(middleware.ContextValidatedDeviceKey, models.WindowsDevice{HardwareID: c.GetHeader("X-Device-Id")})
}

func relayTestInvitation(t *testing.T, relay *remoteRelay, hardwareID string) string {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if item, ok := relay.sessions.Load(hardwareID); ok {
			return item.(*remoteSession).invitation
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("remote session did not start")
	return ""
}

func TestRemoteRelayRejectsAnotherDevicesInvitation(t *testing.T) {
	relay := newRemoteRelay("test", "/agent", "", false)
	relay.sessions.Store("expected", &remoteSession{invitation: "new-invitation"})
	for _, tc := range []struct {
		device, invitation string
		status             int
	}{
		{"other", "new-invitation", http.StatusNotFound},
		{"expected", "expired-invitation", http.StatusForbidden},
		{"expected", "new-invitation", http.StatusBadRequest},
	} {
		router := gin.New()
		router.GET("/agent", setRelayTestDevice, relay.handleAgent)
		req := httptest.NewRequest(http.MethodGet, "/agent?sessionID="+tc.invitation, nil)
		req.Header.Set("X-Device-Id", tc.device)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Errorf("device %s got %d, want %d", tc.device, w.Code, tc.status)
		}
	}
}
