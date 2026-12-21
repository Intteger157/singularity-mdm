package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const noAndroidRemoteSession = "No active remote session"

type androidRemoteSessionView struct {
	Status      string  `json:"status"`
	AgentStatus *string `json:"agentStatus" gorm:"column:agentstatus"`
	SessionID   *string `json:"sessionId" gorm:"column:sessionid"`
	Password    *string `json:"password"`
	RequestedAt *int64  `json:"requestedAt" gorm:"column:requestedat"`
	UpdatedAt   *int64  `json:"updatedAt" gorm:"column:updatedat"`
	ServerURL   *string `json:"serverUrl" gorm:"column:serverurl"`
	ViewerURL   *string `json:"viewerUrl" gorm:"-"`
}

func readAndroidRemoteSession(database *gorm.DB, device androidSyncDevice) (androidRemoteSessionView, error) {
	view := androidRemoteSessionView{Status: "idle"}
	err := database.Raw(`
		SELECT s.status, s.agentstatus, s.sessionid, s.password, s.requestedat, s.updatedat, c.serverurl
		FROM plugin_deviceremote_session s
		LEFT JOIN plugin_deviceremote_settings c ON c.customerid = s.customerid
		WHERE s.deviceid = ? AND s.customerid = ?`, device.ID, device.CustomerID).Scan(&view).Error
	if err != nil {
		return view, err
	}
	if view.AgentStatus != nil {
		agentStatus := trimAndroidRemoteText(*view.AgentStatus)
		view.AgentStatus = &agentStatus
	}
	if view.ServerURL != nil {
		base := normalizeAndroidRemoteURL(*view.ServerURL)
		view.ServerURL = nil
		if base != "" {
			view.ServerURL = &base
			if view.SessionID != nil && view.Password != nil {
				delimiter := "?"
				if strings.Contains(base, "?") {
					delimiter = "&"
				}
				viewerURL := base + delimiter + "session=" + *view.SessionID + "&pin=" + *view.Password
				view.ViewerURL = &viewerURL
			}
		}
	}
	return view, nil
}

func AndroidLegacyRemoteSession(c *gin.Context) {
	database, device, err := androidRemoteDevice(c, "")
	if err != nil {
		legacyPublicResult(c, err, "android-remote-session")
		return
	}
	view, err := readAndroidRemoteSession(database, device)
	if err != nil {
		legacyPublicResult(c, err, "android-remote-session")
		return
	}
	if view.SessionID == nil || view.Password == nil ||
		view.Status == "idle" || view.Status == "stopped" || view.Status == "failed" {
		androidSyncResponse(c, noAndroidRemoteSession)
		return
	}
	c.Header("Cache-Control", "no-store")
	legacyPublicData(c, view)
}

func AndroidLegacyRemoteLaunch(c *gin.Context) {
	acknowledgeAndroidRemote(c, "launched", "launched", false)
}

func AndroidLegacyRemoteStop(c *gin.Context) {
	acknowledgeAndroidRemote(c, "idle", "stopped", true)
}

func acknowledgeAndroidRemote(c *gin.Context, status, agentStatus string, allowMissing bool) {
	var request struct {
		DeviceID string `json:"deviceId"`
	}
	if err := json.NewDecoder(c.Request.Body).Decode(&request); err != nil && !errors.Is(err, io.EOF) {
		c.Status(http.StatusBadRequest)
		return
	}
	database, device, err := androidRemoteDevice(c, request.DeviceID)
	if err != nil {
		legacyPublicResult(c, err, "android-remote-ack")
		return
	}
	result := androidRemoteSessionQuery(database, device).UpdateColumns(map[string]any{
		"status": status, "agentstatus": agentStatus, "updatedat": time.Now().UnixMilli(),
	})
	if result.Error == nil && result.RowsAffected == 0 && !allowMissing {
		androidSyncResponse(c, noAndroidRemoteSession)
		return
	}
	legacyPublicResult(c, result.Error, "android-remote-ack")
}

func AndroidLegacyRemoteReport(c *gin.Context) {
	var report struct {
		SessionID   string  `json:"sessionId"`
		AgentStatus *string `json:"agentStatus"`
	}
	if err := json.NewDecoder(c.Request.Body).Decode(&report); err != nil && !errors.Is(err, io.EOF) {
		c.Status(http.StatusBadRequest)
		return
	}
	database, device, err := androidRemoteDevice(c, "")
	if err != nil {
		legacyPublicResult(c, err, "android-remote-report")
		return
	}
	var rejection string
	err = database.Transaction(func(tx *gorm.DB) error {
		var session androidRemoteSessionView
		err := androidRemoteSessionQuery(tx, device).Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("sessionid, agentstatus").Take(&session).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			rejection = noAndroidRemoteSession
		case err != nil:
			return err
		case session.SessionID == nil:
			rejection = noAndroidRemoteSession
		case report.SessionID != "" && report.SessionID != *session.SessionID:
			rejection = "Session mismatch"
		}
		if rejection != "" {
			return nil
		}
		updates := map[string]any{"updatedat": time.Now().UnixMilli()}
		if report.AgentStatus != nil {
			incoming := trimAndroidRemoteText(*report.AgentStatus)
			if !isAndroidRemoteStatusDowngrade(session.AgentStatus, incoming) {
				updates["agentstatus"] = incoming
				switch strings.ToLower(incoming) {
				case "sharing", "connected", "ready":
					updates["status"] = "active"
				case "failed":
					updates["status"] = "failed"
				}
			}
		}
		return androidRemoteSessionQuery(tx, device).UpdateColumns(updates).Error
	})
	if err == nil && rejection != "" {
		androidSyncResponse(c, rejection)
		return
	}
	legacyPublicResult(c, err, "android-remote-report")
}

func androidRemoteDevice(c *gin.Context, fallbackNumber string) (*gorm.DB, androidSyncDevice, error) {
	database := legacyRequestDB(c)
	if database == nil {
		return nil, androidSyncDevice{}, errLegacyDatabaseUnavailable
	}
	number := c.Param("number")
	device, err := lookupCurrentAndroidDevice(database, number)
	if errors.Is(err, gorm.ErrRecordNotFound) && fallbackNumber != "" && fallbackNumber != number {
		device, err = lookupCurrentAndroidDevice(database, fallbackNumber)
	}
	return database, device, err
}

func androidRemoteSessionQuery(database *gorm.DB, device androidSyncDevice) *gorm.DB {
	return database.Table("plugin_deviceremote_session").Where("deviceid = ? AND customerid = ?", device.ID, device.CustomerID)
}

func isAndroidRemoteStatusDowngrade(current *string, incoming string) bool {
	if current == nil {
		return false
	}
	from, to := strings.ToLower(trimAndroidRemoteText(*current)), strings.ToLower(incoming)
	return (from == "sharing" && to == "ready") ||
		((from == "sharing" || from == "ready") && (to == "connected" || to == "launched"))
}

func trimAndroidRemoteText(value string) string {
	return strings.TrimFunc(value, func(char rune) bool { return char <= ' ' })
}

func normalizeAndroidRemoteURL(value string) string {
	value = trimAndroidRemoteText(value)
	if value != "" && !strings.HasSuffix(value, "/") {
		value += "/"
	}
	return value
}
