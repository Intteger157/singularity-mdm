package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestRemoteBrowserTicketIsScopedAndOneTime(t *testing.T) {
	tickets := NewRemoteBrowserTickets()
	tickets.pending["a"] = remoteBrowserTicket{"Bearer console", "device-a", "terminal", time.Now().Add(time.Minute)}
	tickets.pending["expired"] = remoteBrowserTicket{"Bearer console", "device-a", "terminal", time.Now().Add(-time.Minute)}
	router := gin.New()
	router.GET("/terminal/:hardwareId", tickets.Redeem("terminal"), func(c *gin.Context) {
		if c.GetHeader("Authorization") != "Bearer console" {
			t.Error("console credential was not restored")
		}
		c.Status(http.StatusNoContent)
	})
	router.GET("/files/:hardwareId", tickets.Redeem("filexplorer"), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	cases := []struct {
		path string
		code int
	}{
		{"/files/device-a?ticket=a", http.StatusUnauthorized},
		{"/terminal/device-b?ticket=a", http.StatusUnauthorized},
		{"/terminal/device-a?ticket=expired", http.StatusUnauthorized},
		{"/terminal/device-a?ticket=a", http.StatusNoContent},
		{"/terminal/device-a?ticket=a", http.StatusUnauthorized},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != tc.code {
			t.Errorf("%s returned %d, want %d", tc.path, rec.Code, tc.code)
		}
	}
}
