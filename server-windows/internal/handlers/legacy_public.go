package handlers

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func LegacyPublicCORS(c *gin.Context) {
	c.Header("Access-Control-Allow-Origin", "*")
	c.Header("Access-Control-Allow-Methods", "GET, POST, DELETE, PUT")
	c.Header("Access-Control-Allow-Headers", "Content-Type, api_key, Authorization")
}

func legacyServletPath(c *gin.Context) (string, error) {
	// The legacy servlets form-decode the URI path once and ignore the query.
	return url.QueryUnescape(c.Request.URL.EscapedPath())
}

func legacyRequestDB(c *gin.Context) *gorm.DB {
	if db.DB == nil {
		return nil
	}
	return db.DB.WithContext(c.Request.Context()).Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
}

func lookupCurrentAndroidDevice(tx *gorm.DB, number string) (androidSyncDevice, error) {
	var device androidSyncDevice
	err := tx.Table("devices").Select("id, customerid, configurationid").Where("number = ?", number).Take(&device).Error
	return device, err
}

func legacyPublicResult(c *gin.Context, err error, route string) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		androidSyncResponse(c, "error.notfound.device")
	case errors.Is(err, errAndroidPluginDisabled):
		androidSyncResponse(c, "error.resource.disabled")
	case err != nil:
		log.Printf("[%s] request failed (%T)", route, err)
		androidSyncResponse(c, "error.internal.server")
	default:
		androidSyncResponse(c, "")
	}
}

func legacyPublicData(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{"status": "OK", "message": nil, "data": data})
}

type LegacyBranding struct {
	AppName    string `json:"appName"`
	VendorName string `json:"vendorName"`
	VendorLink string `json:"vendorLink"`
	SignupLink string `json:"signupLink"`
	TermsLink  string `json:"termsLink"`
}

func LegacyPublicName(branding LegacyBranding) gin.HandlerFunc {
	return func(c *gin.Context) {
		legacyPublicData(c, branding)
	}
}

func LegacyPublicLogo(filename string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if filename == "" {
			c.Header("Location", "../images/logo.png")
			c.Status(http.StatusTemporaryRedirect)
			return
		}
		file, err := os.Open(filename)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				c.Status(http.StatusNotFound)
			} else {
				c.Status(http.StatusInternalServerError)
			}
			return
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() {
			c.Status(http.StatusInternalServerError)
			return
		}
		c.Header("Cache-Control", "no-cache")
		c.DataFromReader(http.StatusOK, info.Size(), "image/png", file, nil)
	}
}

func authorizedLegacyServlet(c *gin.Context, hashSecret, path string) bool {
	return strings.TrimSpace(hashSecret) != "" &&
		validAndroidRequestSignature(c.GetHeader("X-Request-Signature"), hashSecret, path)
}
