package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

func LegacyMessageReceipt(allowUnsigned bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Old messaging clients send only a numeric message ID. Require a
		// separately configured device allowlist before accepting that protocol.
		if !allowUnsigned {
			c.Status(http.StatusForbidden)
			return
		}
		id, idErr := strconv.Atoi(c.Param("id"))
		status, err := strconv.Atoi(c.Param("status"))
		if idErr != nil || id <= 0 || err != nil || status < 0 || status > 2 {
			c.JSON(http.StatusOK, gin.H{"status": "ERROR", "message": nil, "data": nil})
			return
		}
		database := legacyRequestDB(c)
		if database == nil {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		err = database.Exec(`UPDATE plugin_messaging_messages m SET status = ?
			WHERE m.id = ? AND m.status < ?
			AND EXISTS (SELECT 1 FROM devices d WHERE d.id = m.deviceid AND d.customerid = m.customerid)`,
			status, id, status).Error
		legacyPublicResult(c, err, "legacy-message-receipt")
	}
}
