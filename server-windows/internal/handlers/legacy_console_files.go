package handlers

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/legacyfiles"
	"gorm.io/gorm"
)

type LegacyConsoleFiles struct {
	Directory string
	BaseURL   string
}

type legacyConsoleFile struct {
	ID                   int             `json:"id"`
	FilePath             *string         `json:"filePath" gorm:"column:filepath"`
	Description          *string         `json:"description"`
	ExternalURL          *string         `json:"-" gorm:"column:externalurl"`
	URL                  *string         `json:"url" gorm:"-"`
	Size                 int64           `json:"size" gorm:"-"`
	UploadTime           int64           `json:"uploadTime" gorm:"column:uploadtime"`
	DevicePath           *string         `json:"devicePath" gorm:"column:devicepath"`
	External             bool            `json:"external"`
	ReplaceVariables     bool            `json:"replaceVariables" gorm:"column:replacevariables"`
	UsedByApps           []string        `json:"usedByApps" gorm:"-"`
	UsedByIcons          json.RawMessage `json:"usedByIcons" gorm:"column:iconsjson"`
	UsedByConfigurations json.RawMessage `json:"usedByConfigurations" gorm:"column:configsjson"`
}

func (files LegacyConsoleFiles) Search(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	customer, err := legacyFileCustomer(database, user)
	if err != nil {
		legacyPublicResult(c, err, "legacy-file-search")
		return
	}
	query := database.Table("uploadedfiles f").Select(`f.*,
		COALESCE((SELECT jsonb_agg(i.name ORDER BY i.name) FROM icons i
			WHERE i.fileid = f.id AND i.customerid = f.customerid), '[]'::jsonb) AS iconsjson,
		COALESCE((SELECT jsonb_agg(cfg.name ORDER BY cfg.name) FROM configurationfiles cf
			JOIN configurations cfg ON cfg.id = cf.configurationid
			WHERE cf.fileid = f.id AND cfg.customerid = f.customerid), '[]'::jsonb) AS configsjson`).
		Where("f.customerid = ?", user.CustomerID).Order("f.filepath, f.id")
	if value := c.Param("value"); value != "" {
		pattern := "%" + value + "%"
		query = query.Where("(f.filepath ILIKE ? OR f.description ILIKE ? OR f.externalurl ILIKE ?)", pattern, pattern, pattern)
	}
	rows := make([]legacyConsoleFile, 0)
	if err := query.Find(&rows).Error; err != nil {
		legacyPublicResult(c, err, "legacy-file-search")
		return
	}

	root, err := files.customerRoot(customer)
	if err == nil {
		defer root.Close()
	}
	for i := range rows {
		row := &rows[i]
		if row.External {
			row.URL = row.ExternalURL
			row.FilePath = nil
			row.UploadTime = 0
			continue
		}
		row.Size = -1
		if row.FilePath == nil || !validLegacyFileName(*row.FilePath) {
			continue
		}
		link := androidConfigurationFileURL(files.BaseURL, customer.directory(), *row.FilePath)
		row.URL = &link
		if root != nil {
			if file, err := root.Stat(*row.FilePath); err == nil && file.Mode().IsRegular() {
				row.Size = file.Size()
			}
		}
	}
	legacyPublicData(c, rows)
}

type legacyFileCustomerRow struct {
	FilesDir       *string `gorm:"column:filesdir"`
	Master         bool
	SizeLimit      int `gorm:"column:sizelimit"`
	SingleCustomer bool
}

func (customer legacyFileCustomerRow) directory() string {
	if customer.FilesDir != nil {
		return *customer.FilesDir
	}
	return ""
}

func legacyFileCustomer(database *gorm.DB, user legacyConsoleAccount) (legacyFileCustomerRow, error) {
	var customer legacyFileCustomerRow
	err := database.Table("customers").Select(`filesdir, master, sizelimit,
		NOT EXISTS (SELECT 1 FROM customers WHERE id > 1) AS single_customer`).
		Where("id = ?", user.CustomerID).Take(&customer).Error
	return customer, err
}

func validLegacyFileName(name string) bool {
	return legacyfiles.ValidName(name)
}

func (files LegacyConsoleFiles) customerRoot(customer legacyFileCustomerRow) (*os.Root, error) {
	root, err := os.OpenRoot(files.Directory)
	if err != nil {
		return nil, err
	}
	directory := customer.directory()
	if directory == "" {
		if customer.Master || customer.SingleCustomer {
			return root, nil
		}
		root.Close()
		return nil, fs.ErrPermission
	}
	defer root.Close()
	if !validLegacyFileName(directory) {
		return nil, fs.ErrPermission
	}
	return root.OpenRoot(directory)
}

func (files LegacyConsoleFiles) Limit(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	customer, err := legacyFileCustomer(database, user)
	if err != nil {
		legacyPublicResult(c, err, "legacy-file-limit")
		return
	}
	limit := 0
	var bytes int64
	if !customer.SingleCustomer && !customer.Master && customer.SizeLimit > 0 {
		limit = customer.SizeLimit
		root, err := files.customerRoot(customer)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			legacyPublicResult(c, err, "legacy-file-limit")
			return
		default:
			defer root.Close()
			err := fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if entry.Type().IsRegular() {
					info, err := entry.Info()
					if err != nil {
						return err
					}
					bytes += info.Size()
				}
				return nil
			})
			if err != nil {
				legacyPublicResult(c, err, "legacy-file-limit")
				return
			}
		}
	}
	legacyPublicData(c, gin.H{"sizeLimit": limit, "sizeUsed": bytes / 1048576})
}

func LegacyFileApplications(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	raw := c.Request.URL.EscapedPath()
	encoded := raw[strings.LastIndexByte(raw, '/')+1:]
	segment, err := url.PathUnescape(encoded)
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	link, err := url.QueryUnescape(segment)
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	query := legacyApplicationCatalog(database).
		Where("a.customerid = ? AND ? IN (v.url, v.urlarmeabi, v.urlarm64)", user.CustomerID, link).Order("a.name")
	legacyApplicationRows(c, query, false)
}

type legacyFileConfigurationLink struct {
	ID                *int   `json:"id"`
	ConfigurationID   int    `json:"configurationId" gorm:"column:configurationid"`
	ConfigurationName string `json:"configurationName" gorm:"column:configurationname"`
	CustomerID        int    `json:"customerId" gorm:"column:customerid"`
	FileID            int    `json:"fileId" gorm:"column:fileid"`
	Upload            bool   `json:"upload"`
}

func LegacyFileConfigurations(c *gin.Context, database *gorm.DB, user legacyConsoleAccount) {
	id, ok := parseLegacyRouteID(c, "id")
	if !ok {
		return
	}
	query := legacyConfigurationSearchQuery(database, user, "").
		Select("cf.id, cfg.id AS configurationid, cfg.name AS configurationname, cfg.customerid, f.id AS fileid, cf.id IS NOT NULL AS upload").
		Joins("JOIN uploadedfiles f ON f.id = ? AND f.customerid = cfg.customerid", id).
		Joins("LEFT JOIN configurationfiles cf ON cf.configurationid = cfg.id AND cf.fileid = f.id")
	writeLegacyLookupRows[legacyFileConfigurationLink](c, query, "legacy-file-configurations")
}
