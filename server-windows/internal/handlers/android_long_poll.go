package handlers

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const androidLongPollPath = "/rest/notification/polling/"

// AndroidLongPoll reads commands from the PostgreSQL queue used by the Java writer.
func AndroidLongPoll(timeout time.Duration, hashSecret string, secureEnrollment bool, contextPath string) gin.HandlerFunc {
	return func(c *gin.Context) {
		requestPath, err := legacyServletPath(c)
		if err != nil {
			c.Status(http.StatusBadRequest)
			return
		}
		if secureEnrollment && !authorizedLegacyServlet(c, hashSecret, contextPath+requestPath) {
			c.Status(http.StatusForbidden)
			return
		}

		database := legacyRequestDB(c)
		if database == nil {
			c.Status(http.StatusInternalServerError)
			return
		}
		number := strings.TrimPrefix(requestPath, androidLongPollPath)
		device, err := lookupCurrentAndroidDevice(database, number)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.Status(http.StatusNotFound)
			return
		}
		if err != nil {
			log.Printf("[android-long-poll] device lookup failed (%T)", err)
			c.Status(http.StatusInternalServerError)
			return
		}

		deadline := time.NewTimer(timeout)
		defer deadline.Stop()
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		ctx := c.Request.Context()
		for ctx.Err() == nil {
			var found bool
			err := database.Transaction(func(tx *gorm.DB) error {
				var messages []androidPushMessage
				if err := claimAndroidPushMessages(tx, device.ID, &messages); err != nil || len(messages) == 0 {
					return err
				}
				found = true
				return writeAndroidLongPoll(c, messages)
			})
			if err != nil {
				if ctx.Err() == nil {
					log.Printf("[android-long-poll] command delivery failed (%T)", err)
					if !c.Writer.Written() {
						c.Status(http.StatusInternalServerError)
					}
				}
				return
			}
			if found {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-deadline.C:
				legacyPublicData(c, []androidPushMessage{})
				return
			case <-ticker.C:
			}
		}
	}
}

func writeAndroidLongPoll(c *gin.Context, messages []androidPushMessage) error {
	if err := c.Request.Context().Err(); err != nil {
		return err
	}
	// Bound the write while the queue rows are locked. Roll back on a known send failure.
	var writer http.ResponseWriter = c.Writer
	if wrapper, ok := writer.(interface{ Unwrap() http.ResponseWriter }); ok {
		writer = wrapper.Unwrap()
	}
	controller := http.NewResponseController(writer)
	err := controller.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	if err == nil {
		defer controller.SetWriteDeadline(time.Time{})
	}
	c.Header("Content-Type", "application/json")
	c.Status(http.StatusOK)
	if err := json.NewEncoder(c.Writer).Encode(gin.H{"status": "OK", "message": nil, "data": messages}); err != nil {
		return err
	}
	return controller.Flush()
}
