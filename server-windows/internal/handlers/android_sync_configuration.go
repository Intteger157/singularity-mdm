package handlers

import (
	"bytes"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/netip"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/db"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type AndroidConfigurationOptions struct {
	BaseURL                    string
	HashSecret                 string
	SecureEnrollment           bool
	PreventDuplicateEnrollment bool
	AppName                    string
	Vendor                     string
}

// AndroidSyncConfiguration serves both the legacy configuration refresh and QR enrollment.
func AndroidSyncConfiguration(options AndroidConfigurationOptions, resolveIP func(*http.Request) netip.Addr) gin.HandlerFunc {
	return func(c *gin.Context) {
		number := c.Param("deviceId")
		if options.HashSecret == "" || options.BaseURL == "" {
			androidSyncResponse(c, "error.internal.server")
			return
		}
		var enrollment *androidEnrollmentOptions
		if c.Request.Method == http.MethodPost {
			err := json.NewDecoder(c.Request.Body).Decode(&enrollment)
			if err != nil && !errors.Is(err, io.EOF) {
				c.Status(http.StatusBadRequest)
				return
			}
		}
		if options.SecureEnrollment && !validAndroidRequestSignature(c.GetHeader("X-Request-Signature"), options.HashSecret, number) {
			androidSyncResponse(c, "error.permission.denied")
			return
		}
		if db.DB == nil {
			androidSyncResponse(c, "error.internal.server")
			return
		}

		arch := "arm64"
		if values := c.Request.Header.Values("X-CPU-Arch"); len(values) > 0 {
			arch, _, _ = strings.Cut(values[0], "-")
		}
		var body []byte
		database := db.DB.WithContext(c.Request.Context()).Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
		err := database.Transaction(func(tx *gorm.DB) error {
			device, newNumber, err := prepareAndroidConfigurationDevice(tx, number, c.Request.Method == http.MethodPost, enrollment, options.PreventDuplicateEnrollment)
			if err != nil {
				return err
			}
			data, err := buildAndroidConfiguration(tx, device, newNumber, arch, options)
			if err != nil {
				return err
			}
			body, err = json.Marshal(data)
			return err
		})
		switch {
		case errors.Is(err, errAndroidDuplicateEnrollment):
			androidSyncResponse(c, "error.duplicate.device")
		case errors.Is(err, errAndroidConfigurationDeviceNotFound):
			androidSyncResponse(c, "error.notfound.device")
		case err != nil:
			log.Printf("[android-sync-configuration] request failed (%T)", err)
			androidSyncResponse(c, "error.internal.server")
		default:
			respondAndroidConfiguration(c, options.HashSecret, body, resolveIP(c.Request))
		}
	}
}

func validAndroidRequestSignature(signature, secret, number string) bool {
	provided, err := hex.DecodeString(signature)
	if err != nil {
		return false
	}
	digest := sha1.Sum([]byte(secret + number))
	return subtle.ConstantTimeCompare(digest[:], provided) == 1
}

func respondAndroidConfiguration(c *gin.Context, secret string, data []byte, ip netip.Addr) {
	// The launcher hashes the literal data substring after Java's ASCII whitespace removal.
	compact := bytes.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\n', '\v', '\f', '\r':
			return -1
		default:
			return r
		}
	}, data)
	digest := sha1.New()
	digest.Write([]byte(secret))
	digest.Write(compact)
	c.Header("X-Response-Signature", strings.ToUpper(hex.EncodeToString(digest.Sum(nil))))
	if ip.IsValid() {
		c.Header("X-IP-Address", ip.String())
	}
	body := append([]byte(`{"status":"OK","message":null,"data":`), data...)
	body = append(body, '}')
	c.Data(http.StatusOK, "application/json", body)
}
