package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/Intteger157/singularity-mdm/server-windows/internal/auth"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/legacyfiles"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// CheckStandalone validates the database requirements before the Java service is stopped.
func CheckStandalone(ctx context.Context, dsn string) error {
	database, err := openDatabase(dsn, &gorm.Config{Logger: logger.Discard})
	if err != nil {
		return err
	}
	defer closeDatabase(database)
	return database.WithContext(ctx).Transaction(checkStandaloneSchema, &sql.TxOptions{ReadOnly: true})
}

func checkStandaloneSchema(tx *gorm.DB) error {
	if _, err := legacySchemaBootstrapped(tx); err != nil {
		return err
	}
	if err := checkLegacySchema(tx); err != nil {
		return err
	}
	var twoFactorEnabled bool
	if err := tx.Raw("SELECT EXISTS (SELECT 1 FROM settings WHERE twofactor)").Scan(&twoFactorEnabled).Error; err != nil {
		return err
	}
	if twoFactorEnabled {
		return errors.New("standalone mode requires a compatible sign-in provider for organizations using Java two-factor authentication")
	}
	return nil
}

// PrepareStandalone checks the installed schema and finishes the data updates
// otherwise performed by Java at startup. Existing identities and tokens remain valid.
func PrepareStandalone(ctx context.Context, dsn, filesDirectory string, fastSearchChars int) error {
	database, err := openDatabase(dsn, &gorm.Config{Logger: logger.Discard})
	if err != nil {
		return err
	}
	defer closeDatabase(database)
	return database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockLegacySchema(tx); err != nil {
			return err
		}
		if err := checkStandaloneSchema(tx); err != nil {
			return err
		}
		if err := legacyfiles.MigrateConfigurationFiles(tx, filesDirectory); err != nil {
			return fmt.Errorf("file migration: %w", err)
		}
		if err := upgradeLegacyPasswords(tx); err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE devices SET fastsearch = right(number, ?)
			WHERE fastsearch IS DISTINCT FROM right(number, ?)`, fastSearchChars, fastSearchChars).Error; err != nil {
			return err
		}
		return recordLegacySchemaVersion(tx, standaloneMigrationVersion)
	})
}

func upgradeLegacyPasswords(tx *gorm.DB) error {
	var users []struct {
		ID       int
		Password string
	}
	if err := tx.Raw(`SELECT id, password FROM users WHERE password ~ '^[0-9A-Fa-f]{32}$' ORDER BY id FOR UPDATE`).Scan(&users).Error; err != nil {
		return err
	}
	for _, user := range users {
		digest := auth.HashPasswordFromMD5(strings.ToUpper(user.Password))
		if err := tx.Exec("UPDATE users SET password = ? WHERE id = ?", digest, user.ID).Error; err != nil {
			return err
		}
	}
	return nil
}
