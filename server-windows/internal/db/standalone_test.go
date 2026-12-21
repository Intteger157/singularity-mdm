package db

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/Intteger157/singularity-mdm/server-windows/internal/auth"
	"github.com/Intteger157/singularity-mdm/server-windows/internal/testsupport"
)

func TestPrepareStandalonePreservesCredentialsAndDevices(t *testing.T) {
	const schema = "it_standalone_upgrade"
	database := testsupport.OpenSchema(t, schema)
	dsn := os.Getenv(testsupport.DatabaseURLEnv) + " search_path=" + schema
	ctx := context.Background()
	filesDir := t.TempDir()
	if err := BootstrapLegacySchema(ctx, dsn, "test-standalone-admin-password"); err != nil {
		t.Fatal(err)
	}
	const oldDigest = "21232f297a57a5a743894a0e4a801fc3"
	if err := database.Exec("UPDATE users SET password=?, authtoken='existing-token' WHERE id=1", oldDigest).Error; err != nil {
		t.Fatal(err)
	}
	if err := database.Exec(`
		INSERT INTO devices (id, number, oldnumber, configurationid, customerid) VALUES (9, 'example-12345', 'previous', 1, 1);
		UPDATE settings SET twofactor=true WHERE customerid=1;
	`).Error; err != nil {
		t.Fatal(err)
	}
	if err := PrepareStandalone(ctx, dsn, filesDir, 5); err == nil || !strings.Contains(err.Error(), "two-factor") {
		t.Fatalf("standalone with 2FA = %v, want rejection", err)
	}
	if err := CheckStandalone(ctx, dsn); err == nil || !strings.Contains(err.Error(), "two-factor") {
		t.Fatalf("preflight with 2FA = %v, want rejection", err)
	}
	if err := database.Exec(`
		UPDATE settings SET twofactor=false WHERE customerid=1;
		INSERT INTO configurationfiles (id, configurationid, externalurl) VALUES (88, 1, 'https://test.invalid/file');
	`).Error; err != nil {
		t.Fatal(err)
	}
	if err := PrepareStandalone(ctx, dsn, filesDir, 5); err == nil || !strings.Contains(err.Error(), "file migration") {
		t.Fatalf("standalone with old file = %v, want rejection", err)
	}
	var password, token, fastSearch, oldNumber string
	if err := database.Raw("SELECT password FROM users WHERE id=1").Row().Scan(&password); err != nil || password != oldDigest {
		t.Fatalf("failed preflight wrote data: %v", err)
	}
	if err := database.Exec("DELETE FROM configurationfiles WHERE id=88").Error; err != nil {
		t.Fatal(err)
	}
	if err := CheckStandalone(ctx, dsn); err != nil {
		t.Fatal(err)
	}
	if err := database.Raw("SELECT password FROM users WHERE id=1").Row().Scan(&password); err != nil || password != oldDigest {
		t.Fatalf("preflight changed password data: %v", err)
	}
	for i := 0; i < 2; i++ {
		if err := PrepareStandalone(ctx, dsn, filesDir, 5); err != nil {
			t.Fatal(err)
		}
	}
	if err := database.Raw(`SELECT u.password, u.authtoken, d.fastsearch, d.oldnumber
		FROM users u JOIN devices d ON d.customerid=u.customerid WHERE u.id=1 AND d.id=9
	`).Row().Scan(&password, &token, &fastSearch, &oldNumber); err != nil {
		t.Fatal(err)
	}
	if password != auth.HashPasswordFromMD5(strings.ToUpper(oldDigest)) || token != "existing-token" ||
		fastSearch != "12345" || oldNumber != "previous" {
		t.Fatal("startup changed existing identity, token or password incorrectly")
	}
	if err := BootstrapLegacySchema(ctx, dsn, ""); err != nil {
		t.Fatalf("recheck bootstrapped schema after standalone: %v", err)
	}
}
