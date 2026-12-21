package handlers

import (
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/models"
)

type taskManagerRelay = remoteRelay

func newTaskManagerRelay() *taskManagerRelay {
	return newRemoteRelay(models.CommandNameStartTaskManager, "/api/taskmgr/agent", `{"type":"error","message":"Agent did not connect. The device may be offline."}`, true)
}

func (h *WindowsHandler) HandleAdminTaskManager(c *gin.Context) {
	h.taskManagerRelay.handleAdmin(c, resolveTaskManagerSessionID(c))
}

func (h *WindowsHandler) HandleAgentTaskManager(c *gin.Context) {
	h.taskManagerRelay.handleAgent(c)
}

func resolveTaskManagerSessionID(c *gin.Context) string {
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
