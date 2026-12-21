package handlers

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/models"
)

type terminalRelay = remoteRelay

func newTerminalRelay() *terminalRelay {
	return newRemoteRelay(models.CommandNameRemoteSupport, "/api/terminal/client", "\r\nAgent did not connect. The device may be offline.\r\n", false)
}

func (h *WindowsHandler) HandleAdminTerminal(c *gin.Context) {
	h.terminalRelay.handleAdmin(c, resolveTerminalSessionID(c))
}

func (h *WindowsHandler) HandleAgentTerminal(c *gin.Context) {
	h.terminalRelay.handleAgent(c)
}

func resolveTerminalSessionID(c *gin.Context) string {
	if id := strings.TrimSpace(c.Query("sessionID")); id != "" {
		return id
	}
	if id := strings.TrimSpace(c.Query("deviceID")); id != "" {
		return id
	}
	if id := strings.TrimSpace(c.Param("hardwareId")); id != "" {
		return id
	}
	return strings.TrimSpace(c.GetHeader("X-Device-Id"))
}
