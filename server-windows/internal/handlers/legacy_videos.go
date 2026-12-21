package handlers

import (
	"net/http"
	"net/url"
	"os"
	"path"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type LegacyVideos struct {
	BaseURL   string
	Directory string
}

func (videos LegacyVideos) Upload(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	// This is a shared installation directory, so only an installation administrator may replace media.
	if !user.SuperAdmin {
		androidSyncResponse(c, "error.permission.denied")
		return
	}
	input, name, err := openLegacyMultipart(c, legacyUploadLimit)
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	defer input.Close()
	err = os.MkdirAll(videos.Directory, 0755)
	if err != nil {
		legacyPublicResult(c, err, "legacy-video-upload")
		return
	}
	err = database.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext('hmdm.legacy.video'), hashtext(?))", name).Error; err != nil {
			return err
		}
		root, err := os.OpenRoot(videos.Directory)
		if err != nil {
			return err
		}
		change := legacyFileMutation{root: root}
		err = change.install(name, input, true)
		change.finish(err == nil)
		return err
	})
	if err != nil {
		legacyPublicResult(c, err, "legacy-video-upload")
		return
	}
	legacyPublicData(c, gin.H{"path": videos.BaseURL + "/rest/videos/" + url.PathEscape(name)})
}

func (videos LegacyVideos) Download(c *gin.Context) {
	name := legacyFileRouteName(c)
	if !validLegacyStoredPath(name) || name != path.Base(name) {
		c.Status(http.StatusNotFound)
		return
	}
	root, err := os.OpenRoot(videos.Directory)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	defer root.Close()
	file, err := openLegacyRegular(root, name)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	legacyResponseDownload(c, name, file)
}
