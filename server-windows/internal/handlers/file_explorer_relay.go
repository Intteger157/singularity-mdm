package handlers

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/models"
)

type fileExplorerRelay = remoteRelay

func newFileExplorerRelay() *fileExplorerRelay {
	return newRemoteRelay(models.CommandNameStartFileExplorer, "/api/filexplorer/agent", `{"type":"error","message":"Agent did not connect. The device may be offline."}`, false)
}

func (h *WindowsHandler) HandleAdminFileExplorer(c *gin.Context) {
	h.fileExplorerRelay.handleAdmin(c, resolveFileExplorerSessionID(c))
}

func (h *WindowsHandler) HandleAgentFileExplorer(c *gin.Context) {
	h.fileExplorerRelay.handleAgent(c)
}

func resolveFileExplorerSessionID(c *gin.Context) string {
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
