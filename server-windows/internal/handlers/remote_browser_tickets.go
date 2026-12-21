package handlers

import (
	"crypto/rand"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const remoteTicketLifetime = 30 * time.Second

type remoteBrowserTicket struct {
	authorization string
	hardwareID    string
	action        string
	expiry        time.Time
}

type RemoteBrowserTickets struct {
	mu      sync.Mutex
	pending map[string]remoteBrowserTicket
}

func NewRemoteBrowserTickets() *RemoteBrowserTickets {
	return &RemoteBrowserTickets{pending: make(map[string]remoteBrowserTicket)}
}

func (t *RemoteBrowserTickets) Issue(c *gin.Context) {
	var request struct {
		Kind       string `json:"kind"`
		HardwareID string `json:"hardwareId"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid remote ticket request"})
		return
	}
	switch request.Kind {
	case "terminal", "taskmgr", "filexplorer":
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid remote session type"})
		return
	}
	hardwareID := strings.TrimSpace(request.HardwareID)
	authorization := strings.TrimSpace(c.GetHeader("Authorization"))
	if hardwareID == "" || len(hardwareID) > 256 || extractBearerToken(authorization) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "device and console credential are required"})
		return
	}
	now := time.Now()
	t.mu.Lock()
	for key, entry := range t.pending {
		if !now.Before(entry.expiry) {
			delete(t.pending, key)
		}
	}
	if len(t.pending) >= 2048 {
		t.mu.Unlock()
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "too many pending remote tickets"})
		return
	}
	ticket := rand.Text()
	t.pending[ticket] = remoteBrowserTicket{authorization, hardwareID, request.Kind, now.Add(remoteTicketLifetime)}
	t.mu.Unlock()

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"ticket": ticket})
}

func (t *RemoteBrowserTickets) Redeem(kind string) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := c.Query("ticket")
		hardwareID := resolveTerminalSessionID(c)
		t.mu.Lock()
		ticket, ok := t.pending[key]
		if ok && time.Now().Before(ticket.expiry) && ticket.action == kind && ticket.hardwareID == hardwareID {
			delete(t.pending, key)
		} else {
			ok = false
		}
		t.mu.Unlock()
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired remote session ticket"})
			return
		}
		// AdminAuth revalidates the console token and the current user role.
		c.Request.Header.Set("Authorization", ticket.authorization)
		c.Next()
	}
}
