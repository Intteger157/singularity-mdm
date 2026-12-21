package db

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/Intteger157/singularity-mdm/server-windows/internal/testsupport"
)

func TestBootstrapLegacySchema(t *testing.T) {
	const schema = "it_legacy_bootstrap"
	database := testsupport.OpenSchema(t, schema)
	dsn := os.Getenv(testsupport.DatabaseURLEnv) + " search_path=" + schema
	ctx := context.Background()

	if err := CheckLegacySchema(ctx, dsn); err == nil || !strings.Contains(err.Error(), "users.authtoken") {
		t.Fatalf("check empty schema = %v, want missing column error", err)
	}
	if err := BootstrapLegacySchema(ctx, dsn, ""); err == nil {
		t.Fatal("bootstrapped without an admin password")
	}
	const initialPassword = "test-bootstrap-password"
	if err := BootstrapLegacySchema(ctx, dsn, initialPassword); err != nil {
		t.Fatalf("bootstrap empty schema: %v", err)
	}
	if err := CheckLegacySchema(ctx, dsn); err != nil {
		t.Fatalf("check bootstrapped schema: %v", err)
	}

	type seed struct {
		Password       string
		QRKey          string
		DevicePassword string
	}
	readSeed := func() seed {
		t.Helper()
		var current seed
		result := database.Raw(`
			SELECT u.password, c.qrcodekey AS qr_key, c.password AS device_password
			FROM users u
			JOIN userroles r ON r.id = u.userroleid
			JOIN settings s ON s.customerid = u.customerid
			JOIN configurations c ON c.customerid = u.customerid
			WHERE u.login = 'admin' AND r.id = 2 AND c.id = 1`).Scan(&current)
		if result.Error != nil || result.RowsAffected != 1 {
			t.Fatalf("read initial admin, settings and configuration: %v, rows = %d", result.Error, result.RowsAffected)
		}
		return current
	}
	first := readSeed()
	if len(first.Password) != 40 || len(first.QRKey) != 32 || len(first.DevicePassword) != 32 || first.Password == initialPassword {
		t.Fatal("bootstrap must create a compatible console password hash, launcher password and QR key")
	}
	if err := BootstrapLegacySchema(ctx, dsn, "unrelated-password"); err != nil {
		t.Fatalf("repeat bootstrap: %v", err)
	}
	if again := readSeed(); again != first {
		t.Fatal("repeated bootstrap changed admin credentials or QR key")
	}
	if err := database.Exec("DROP TABLE pendingpushes").Error; err != nil {
		t.Fatal(err)
	}
	if err := BootstrapLegacySchema(ctx, dsn, ""); err == nil || !strings.Contains(err.Error(), "pendingpushes.status") {
		t.Fatalf("bootstrap with drifted schema = %v, want missing column error", err)
	}
}

func TestBootstrapLegacySchemaPreservesExistingSchema(t *testing.T) {
	const schema = "it_legacy_bootstrap_existing"
	database := testsupport.OpenSchema(t, schema)
	dsn := os.Getenv(testsupport.DatabaseURLEnv) + " search_path=" + schema
	if err := database.Exec(`
		CREATE TABLE devices (id int PRIMARY KEY, number text);
		INSERT INTO devices VALUES (17, 'registered-device');`).Error; err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := CheckLegacySchema(ctx, dsn); err == nil {
		t.Fatal("check accepted partial legacy schema")
	}
	if err := BootstrapLegacySchema(ctx, dsn, "test-bootstrap-password"); err == nil || !strings.Contains(err.Error(), "requires an empty schema") {
		t.Fatalf("bootstrap existing schema = %v, want rejection", err)
	}
	var persisted string
	if err := database.Raw("SELECT number FROM devices WHERE id = 17").Scan(&persisted).Error; err != nil {
		t.Fatal(err)
	}
	if persisted != "registered-device" || database.Migrator().HasTable("hmdm_schema_migrations") {
		t.Fatal("schema commands modified existing data or history")
	}
}
