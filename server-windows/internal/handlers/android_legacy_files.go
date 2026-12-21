package handlers

import (
	"errors"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/gin-gonic/gin"
)

func AndroidLegacyDownload(directory, hashSecret string, secureEnrollment bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		requestPath, err := legacyServletPath(c)
		if err != nil {
			c.Status(http.StatusBadRequest)
			return
		}
		name := strings.TrimPrefix(requestPath, "/files/")
		if name == "." || !fs.ValidPath(name) || strings.ContainsAny(name, "\\:\x00") {
			c.Status(http.StatusNotFound)
			return
		}
		escapedName := strings.TrimPrefix(c.Request.URL.EscapedPath(), "/files/")
		if secureEnrollment && !authorizedLegacyServlet(c, hashSecret, name) &&
			!authorizedLegacyServlet(c, hashSecret, escapedName) {
			database := legacyRequestDB(c)
			if database == nil {
				c.Status(http.StatusInternalServerError)
				return
			}
			// Main launcher APKs are downloaded without a signature during QR enrollment.
			// Escape SQL wildcards so the exemption applies to the requested file suffix.
			escape := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")
			var mainAPK bool
			err := database.Raw(`SELECT EXISTS (
				SELECT 1 FROM applicationversions v JOIN configurations c ON c.mainappid = v.id
				WHERE v.url ILIKE ? ESCAPE '!' OR v.url ILIKE ? ESCAPE '!')`,
				"%/"+escape.Replace(name), "%/"+escape.Replace(escapedName)).Scan(&mainAPK).Error
			if err != nil {
				log.Printf("[android-legacy-files] main APK lookup failed (%T)", err)
				c.Status(http.StatusInternalServerError)
				return
			}
			if !mainAPK {
				c.Status(http.StatusForbidden)
				return
			}
		}

		root, err := os.OpenRoot(directory)
		if err != nil {
			log.Printf("[android-legacy-files] could not open configured directory (%T)", err)
			c.Status(http.StatusServiceUnavailable)
			return
		}
		defer root.Close()
		info, err := root.Stat(name)
		if err != nil || !info.Mode().IsRegular() {
			c.Status(http.StatusNotFound)
			return
		}
		file, err := root.Open(name)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				log.Printf("[android-legacy-files] could not open file (%T)", err)
			}
			c.Status(http.StatusNotFound)
			return
		}
		defer file.Close()
		info, err = file.Stat()
		if err != nil || !info.Mode().IsRegular() {
			c.Status(http.StatusNotFound)
			return
		}

		c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(name)}))
		c.Header("X-Content-Type-Options", "nosniff")
		if strings.HasSuffix(name, ".apk") {
			c.Header("Content-Type", "application/vnd.android.package-archive")
		} else {
			c.Header("Content-Type", "application/octet-stream")
		}
		http.ServeContent(c.Writer, c.Request, path.Base(name), info.ModTime(), file)
	}
}
