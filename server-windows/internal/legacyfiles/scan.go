package legacyfiles

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"path"
	"strings"
	"time"

	"github.com/Intteger157/singularity-mdm/server-windows/internal/storage"
	"gorm.io/gorm"
)

// RunScanner refreshes the Android file catalog on the legacy hourly cadence.
func RunScanner(ctx context.Context, database *gorm.DB, filesDirectory string) {
	timer := time.NewTimer(5 * time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if err := scanFiles(ctx, database, filesDirectory); err != nil {
				log.Printf("[legacy-files] scan: %v", err)
			}
			timer.Reset(time.Hour)
		}
	}
}

func scanFiles(ctx context.Context, database *gorm.DB, filesDirectory string) error {
	database = database.WithContext(ctx)
	customers, single, err := readCustomers(database)
	if err != nil {
		return err
	}
	var result error
	for _, owner := range customers {
		if err := ctx.Err(); err != nil {
			return errors.Join(result, err)
		}
		if owner.Master || (!single && owner.Directory == "") {
			continue
		}
		if err := validateTenantPath(customers, owner, ""); err != nil {
			result = errors.Join(result, err)
			continue
		}
		if err := scanCustomerFiles(ctx, database, filesDirectory, owner, single); err != nil {
			result = errors.Join(result, fmt.Errorf("customer %d: %w", owner.ID, err))
		}
	}
	return result
}

func scanCustomerFiles(ctx context.Context, database *gorm.DB, filesDirectory string, owner customer, single bool) error {
	root, err := openCustomerRoot(filesDirectory, owner.Directory, single)
	if errors.Is(err, fs.ErrNotExist) && owner.Directory != "" {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	return database.Transaction(func(tx *gorm.DB) error {
		// Match the lock taken by console uploads and deletes for this customer.
		var id int
		if err := tx.Raw("SELECT id FROM customers WHERE id = ? FOR NO KEY UPDATE", owner.ID).Row().Scan(&id); err != nil {
			return err
		}
		return fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if name == "." {
				return nil
			}
			if strings.HasPrefix(entry.Name(), ".") || (owner.Directory == "" && reservedRootDirectory(name)) {
				if entry.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			ext := strings.ToLower(path.Ext(name))
			if !entry.Type().IsRegular() || !ValidName(name) || ext == ".apk" || ext == ".xapk" {
				return nil
			}
			info, err := entry.Info()
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			return upsertScannedFile(tx, owner.ID, name, info.ModTime().UnixMilli())
		})
	})
}

func reservedRootDirectory(name string) bool {
	switch strings.ToLower(name) {
	case "apps", "files", storage.AutopilotSubdir:
		return true
	default:
		return false
	}
}

func upsertScannedFile(tx *gorm.DB, customerID int, name string, uploadTime int64) error {
	return tx.Exec(`
		WITH refreshed AS (
			UPDATE uploadedfiles SET uploadtime = ?
			WHERE customerid = ? AND filepath = ? AND NOT external AND uploadtime IS DISTINCT FROM ?
		)
		INSERT INTO uploadedfiles (customerid, filepath, uploadtime)
		SELECT ?, ?, ? WHERE NOT EXISTS (
			SELECT 1 FROM uploadedfiles WHERE customerid = ? AND filepath = ? AND NOT external
		)`, uploadTime, customerID, name, uploadTime, customerID, name, uploadTime, customerID, name).Error
}
