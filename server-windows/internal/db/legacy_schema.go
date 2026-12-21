package db

import (
	"context"
	"crypto/md5"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/Intteger157/singularity-mdm/server-windows/internal/auth"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

//go:embed legacy_baseline.sql
var legacyBaselineSQL string

const (
	legacyBaselineVersion      = 1
	standaloneMigrationVersion = 2
)

// CheckLegacySchema verifies the common Android and console schema without writing to it.
func CheckLegacySchema(ctx context.Context, dsn string) error {
	database, err := openDatabase(dsn, &gorm.Config{Logger: logger.Discard})
	if err != nil {
		return err
	}
	defer closeDatabase(database)
	return database.WithContext(ctx).Transaction(checkLegacySchema, &sql.TxOptions{ReadOnly: true})
}

func checkLegacySchema(tx *gorm.DB) error {
	var missing []string
	err := tx.Raw(`
		WITH required(table_name, column_name) AS (VALUES
			('customers', 'filesdir'), ('settings', 'twofactor'),
			('userroles', 'superadmin'), ('permissions', 'name'), ('userrolepermissions', 'permissionid'),
			('users', 'customerid'), ('users', 'userroleid'), ('users', 'authtoken'),
			('users', 'password'), ('users', 'lastloginfail'), ('users', 'twofactoraccepted'),
			('configurations', 'qrcodekey'), ('configurations', 'pushoptions'), ('configurations', 'downloadupdates'),
			('devices', 'number'), ('devices', 'oldnumber'), ('devices', 'configurationid'),
			('devices', 'fastsearch'), ('devices', 'lastupdate'),
			('groups', 'customerid'), ('devicegroups', 'deviceid'),
			('applications', 'latestversion'), ('applicationversions', 'applicationid'),
			('configurationapplications', 'applicationid'), ('configurationfiles', 'fileid'),
			('uploadedfiles', 'customerid'), ('pushmessages', 'deviceid'), ('pendingpushes', 'status'),
			('plugins', 'identifier')
		)
		SELECT r.table_name || '.' || r.column_name
		FROM required r
		WHERE NOT EXISTS (
			SELECT 1 FROM information_schema.columns c
			WHERE c.table_schema = current_schema()
				AND c.table_name = r.table_name AND c.column_name = r.column_name
		)
		ORDER BY r.table_name, r.column_name`).Scan(&missing).Error
	if err != nil {
		return fmt.Errorf("inspect legacy schema: %w", err)
	}
	if len(missing) != 0 {
		return fmt.Errorf("legacy schema is missing required columns: %s", strings.Join(missing, ", "))
	}
	return nil
}

// BootstrapLegacySchema installs the private-edition baseline in a dedicated empty schema.
func BootstrapLegacySchema(ctx context.Context, dsn, password string) error {
	database, err := openDatabase(dsn, &gorm.Config{Logger: logger.Discard})
	if err != nil {
		return err
	}
	defer closeDatabase(database)
	return database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockLegacySchema(tx); err != nil {
			return err
		}
		bootstrapped, err := legacySchemaBootstrapped(tx)
		if err != nil {
			return err
		}
		if bootstrapped {
			return checkLegacySchema(tx)
		}

		var schemaEmpty bool
		if err := tx.Raw(`
			SELECT NOT EXISTS (
				SELECT 1 FROM pg_catalog.pg_class WHERE relnamespace = current_schema()::regnamespace
			) AND NOT EXISTS (
				SELECT 1 FROM pg_catalog.pg_proc WHERE pronamespace = current_schema()::regnamespace
			)`).Scan(&schemaEmpty).Error; err != nil {
			return fmt.Errorf("inspect bootstrap schema: %w", err)
		}
		if !schemaEmpty {
			return fmt.Errorf("bootstrap requires an empty schema, use db-check for an existing installation")
		}
		if len(password) < 12 || len(password) > 128 {
			return fmt.Errorf("HMDM_BOOTSTRAP_ADMIN_PASSWORD must contain 12 to 128 bytes")
		}
		return installLegacyBaseline(tx, password)
	})
}

func lockLegacySchema(tx *gorm.DB) error {
	// Scope the lock and unqualified DDL to the active schema.
	if err := tx.Exec(`SELECT pg_catalog.pg_advisory_xact_lock(2082001, pg_catalog.hashtext(current_schema()))`).Error; err != nil {
		return fmt.Errorf("lock legacy schema: %w", err)
	}
	return tx.Exec(`SELECT pg_catalog.set_config('search_path', pg_catalog.quote_ident(current_schema()), true)`).Error
}

func legacySchemaBootstrapped(tx *gorm.DB) (bool, error) {
	var exists bool
	if err := tx.Raw(`
		SELECT pg_catalog.to_regclass(pg_catalog.quote_ident(current_schema()) || '.hmdm_schema_migrations') IS NOT NULL
	`).Scan(&exists).Error; err != nil || !exists {
		return false, err
	}
	var versions []int
	if err := tx.Raw("SELECT version FROM hmdm_schema_migrations ORDER BY version").Scan(&versions).Error; err != nil {
		return false, err
	}
	var bootstrapped bool
	for _, version := range versions {
		switch version {
		case legacyBaselineVersion:
			bootstrapped = true
		case standaloneMigrationVersion:
		default:
			return false, fmt.Errorf("unsupported schema version %d", version)
		}
	}
	return bootstrapped, nil
}

func recordLegacySchemaVersion(tx *gorm.DB, version int) error {
	if err := tx.Exec(`
		CREATE TABLE IF NOT EXISTS hmdm_schema_migrations (
			version integer PRIMARY KEY,
			applied_at timestamptz NOT NULL DEFAULT now()
		)`).Error; err != nil {
		return fmt.Errorf("create schema migration history: %w", err)
	}
	return tx.Exec("INSERT INTO hmdm_schema_migrations (version) VALUES (?) ON CONFLICT DO NOTHING", version).Error
}

func installLegacyBaseline(tx *gorm.DB, password string) error {
	if err := tx.Exec(legacyBaselineSQL).Error; err != nil {
		return fmt.Errorf("install private schema baseline: %w", err)
	}
	if err := checkLegacySchema(tx); err != nil {
		return err
	}
	checksum := md5.Sum([]byte(password))
	passwordHash := auth.HashPasswordFromMD5(strings.ToUpper(hex.EncodeToString(checksum[:])))
	if err := tx.Exec(`
		INSERT INTO users (id, login, name, password, customerid, userroleid)
		VALUES (1, 'admin', 'admin', ?, 1, 2)`, passwordHash).Error; err != nil {
		return fmt.Errorf("initialize admin account: %w", err)
	}
	if err := tx.Exec("INSERT INTO settings (customerid) VALUES (1)").Error; err != nil {
		return fmt.Errorf("initialize customer settings: %w", err)
	}
	if err := tx.Exec("UPDATE configurations SET password = replace(gen_random_uuid()::text, '-', '') WHERE id = 1").Error; err != nil {
		return fmt.Errorf("initialize launcher administrator password: %w", err)
	}
	return recordLegacySchemaVersion(tx, legacyBaselineVersion)
}
