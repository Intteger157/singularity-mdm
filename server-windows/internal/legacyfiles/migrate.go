package legacyfiles

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"

	"gorm.io/gorm"
)

type fileMetadata struct {
	FilePath         *string `gorm:"column:filepath"`
	Description      *string
	DevicePath       *string `gorm:"column:devicepath"`
	ExternalURL      *string `gorm:"column:externalurl"`
	ReplaceVariables bool    `gorm:"column:replacevariables"`
}

type configurationFile struct {
	ID         int
	CustomerID int
	FileID     *int   `gorm:"column:fileid"`
	LastUpdate *int64 `gorm:"column:lastupdate"`
	Remove     bool
	Metadata   fileMetadata `gorm:"embedded"`
}

// MigrateConfigurationFiles normalizes old links without modifying file contents.
// The caller commits the result with the rest of the standalone database upgrade.
func MigrateConfigurationFiles(tx *gorm.DB, filesDirectory string) error {
	var pending []configurationFile
	if err := tx.Raw(`
		SELECT cf.id, cfg.customerid AS customer_id, cf.fileid, cf.lastupdate, cf.remove,
		       NULLIF(cf.filepath, '') AS filepath, cf.description, NULLIF(cf.devicepath, '') AS devicepath,
		       NULLIF(cf.externalurl, '') AS externalurl, cf.replacevariables
		FROM configurationfiles cf JOIN configurations cfg ON cfg.id = cf.configurationid
		WHERE cf.filepath IS NOT NULL OR cf.externalurl IS NOT NULL OR cf.description IS NOT NULL
			OR cf.checksum IS NOT NULL OR cf.replacevariables
			OR (cf.fileid IS NULL AND NOT cf.remove AND cf.devicepath IS NOT NULL)
		ORDER BY cf.id FOR UPDATE OF cf`).Scan(&pending).Error; err != nil || len(pending) == 0 {
		return err
	}
	customers, single, err := readCustomers(tx)
	if err != nil {
		return err
	}
	byID := make(map[int]customer, len(customers))
	for _, owner := range customers {
		byID[owner.ID] = owner
	}
	for _, row := range pending {
		if err := migrateConfigurationFile(tx, filesDirectory, customers, byID[row.CustomerID], single, row); err != nil {
			return fmt.Errorf("configuration file %d: %w", row.ID, err)
		}
	}
	return nil
}

func migrateConfigurationFile(tx *gorm.DB, filesDirectory string, customers []customer, owner customer, single bool, row configurationFile) error {
	if owner.ID == 0 {
		return errors.New("configuration has no file owner")
	}
	metadata := row.Metadata
	var uploadTime int64
	if row.LastUpdate != nil {
		uploadTime = *row.LastUpdate
	}
	if row.FileID != nil {
		var linked struct {
			Metadata   fileMetadata `gorm:"embedded"`
			UploadTime int64        `gorm:"column:uploadtime"`
		}
		if err := tx.Table("uploadedfiles").
			Select("NULLIF(filepath, '') AS filepath, description, NULLIF(devicepath, '') AS devicepath, NULLIF(externalurl, '') AS externalurl, uploadtime").
			Where("id = ? AND customerid = ?", *row.FileID, owner.ID).Take(&linked).Error; err != nil {
			return fmt.Errorf("lookup catalog record in owning customer: %w", err)
		}
		if metadata.FilePath == nil && metadata.ExternalURL == nil {
			metadata.FilePath, metadata.ExternalURL = linked.Metadata.FilePath, linked.Metadata.ExternalURL
		}
		if metadata.DevicePath == nil {
			metadata.DevicePath = linked.Metadata.DevicePath
		}
		if metadata.Description == nil {
			metadata.Description = linked.Metadata.Description
		}
		uploadTime = linked.UploadTime
	}
	if metadata.DevicePath == nil || *metadata.DevicePath == "" {
		return errors.New("missing device path")
	}

	var fileID *int
	var override *string
	switch {
	case metadata.FilePath != nil && metadata.ExternalURL != nil:
		return errors.New("both local path and external URL are set")
	case metadata.ExternalURL != nil:
		link, err := url.Parse(*metadata.ExternalURL)
		if err != nil || link.Host == "" || (link.Scheme != "https" && link.Scheme != "http") {
			return errors.New("invalid external HTTP URL")
		}
		uploadTime = 0
	case metadata.FilePath != nil:
		if err := validateTenantPath(customers, owner, *metadata.FilePath); err != nil {
			return err
		}
		modified, err := localModificationTime(filesDirectory, owner, single, *metadata.FilePath)
		if err == nil {
			uploadTime = modified
		} else if !row.Remove || !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("read existing local file: %w", err)
		}
	case row.Remove:
		override = metadata.DevicePath
	default:
		return errors.New("missing local path or external URL")
	}
	if override == nil {
		id, err := findOrInsertFile(tx, owner.ID, metadata, uploadTime)
		if err != nil {
			return err
		}
		fileID = &id
	}
	return tx.Exec(`UPDATE configurationfiles SET fileid = ?, devicepath = ?,
		filepath = NULL, externalurl = NULL, description = NULL, checksum = NULL,
		lastupdate = 0, replacevariables = false WHERE id = ?`, fileID, override, row.ID).Error
}

func localModificationTime(filesDirectory string, owner customer, single bool, name string) (int64, error) {
	if !ValidName(name) {
		return 0, fs.ErrPermission
	}
	root, err := openCustomerRoot(filesDirectory, owner.Directory, single || owner.Master)
	if err != nil {
		return 0, err
	}
	defer root.Close()
	if err := checkPath(root, name); err != nil {
		return 0, err
	}
	info, err := root.Stat(name)
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() {
		return 0, fs.ErrInvalid
	}
	return info.ModTime().UnixMilli(), nil
}

func findOrInsertFile(tx *gorm.DB, customerID int, metadata fileMetadata, uploadTime int64) (int, error) {
	var id int
	external := metadata.ExternalURL != nil
	err := tx.Raw(`SELECT id FROM uploadedfiles WHERE customerid = ?
		AND filepath IS NOT DISTINCT FROM ? AND description IS NOT DISTINCT FROM ?
		AND devicepath IS NOT DISTINCT FROM ? AND externalurl IS NOT DISTINCT FROM ?
		AND external = ? AND replacevariables = ? ORDER BY id LIMIT 1`,
		customerID, metadata.FilePath, metadata.Description, metadata.DevicePath, metadata.ExternalURL, external, metadata.ReplaceVariables).Row().Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = tx.Raw(`INSERT INTO uploadedfiles
			(customerid, filepath, description, devicepath, externalurl, external, replacevariables, uploadtime)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
			customerID, metadata.FilePath, metadata.Description, metadata.DevicePath, metadata.ExternalURL, external, metadata.ReplaceVariables, uploadTime).Row().Scan(&id)
	} else if err == nil {
		err = tx.Exec("UPDATE uploadedfiles SET uploadtime = ? WHERE id = ? AND uploadtime IS DISTINCT FROM ?", uploadTime, id, uploadTime).Error
	}
	return id, err
}
