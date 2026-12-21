package db

import (
	"fmt"
	"log"
	"os"
	"time"

	"github.com/Intteger157/singularity-mdm/server-windows/internal/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// DB is the shared PostgreSQL connection used by HTTP handlers.
var DB *gorm.DB

// InitDB connects to PostgreSQL and runs schema migrations.
func InitDB(dsn string) (*gorm.DB, error) {
	database, err := openDatabase(dsn, &gorm.Config{})
	if err != nil {
		return nil, err
	}

	normalizeEnrollmentDownloadTokens(database)

	ensureWindowsDeviceCreatedAtSchema(database)
	ensureWindowsDeviceAgentAuthSchema(database)

	if err := database.AutoMigrate(
		&models.WindowsDevice{},
		&models.WindowsDeviceCommand{},
		&models.DeviceCommandLog{},
		&models.WindowsEnrollmentToken{},
		&models.WindowsEnrollmentProvisioningSettings{},
		&models.WindowsAgentInstaller{},
		&models.WindowsConfigProfile{},
		&models.ConfigurationPolicy{},
		&models.WindowsDeviceGroup{},
		&models.WindowsProfileDevice{},
		&models.WindowsProfileGroup{},
		&models.Application{},
		&models.ApplicationVersion{},
		&models.ProfileApp{},
		&models.WindowsDeviceApp{},
		&models.DeviceAppStatus{},
		&models.StoredFile{},
		&models.ProfileFileDeployment{},
		&models.PowerShellScript{},
		&models.SSOSettings{},
	); err != nil {
		return nil, fmt.Errorf("migrate database: %w", err)
	}

	ensureEnrollmentSettingsSchema(database)
	backfillWindowsDeviceCreatedAt(database)

	if err := migrateRoleMatrix(database); err != nil {
		return nil, fmt.Errorf("migrate role matrix: %w", err)
	}

	if err := migrateWindowsApplicationData(database); err != nil {
		return nil, fmt.Errorf("migrate windows applications: %w", err)
	}

	normalizeEnrollmentDownloadTokens(database)

	DB = database
	return database, nil
}

func openDatabase(dsn string, config *gorm.Config) (*gorm.DB, error) {
	if config.Logger == nil {
		config.Logger = logger.New(log.New(os.Stderr, "", log.LstdFlags), logger.Config{
			SlowThreshold: time.Second, LogLevel: logger.Warn, IgnoreRecordNotFoundError: true, ParameterizedQueries: true,
		})
	}
	database, err := gorm.Open(postgres.Open(dsn), config)
	if err != nil {
		return nil, fmt.Errorf("connect database: %w", err)
	}
	return database, nil
}

func closeDatabase(database *gorm.DB) {
	if connection, err := database.DB(); err == nil {
		connection.Close()
	}
}

func normalizeEnrollmentDownloadTokens(database *gorm.DB) {
	database.Exec(`
		DO $$
		BEGIN
			IF EXISTS (
				SELECT 1 FROM information_schema.columns
				WHERE table_name = 'windows_enrollment_tokens'
				  AND column_name = 'download_token'
			) THEN
				UPDATE windows_enrollment_tokens
				SET download_token = NULL
				WHERE download_token = '';
			END IF;
		END $$;
	`)
}
