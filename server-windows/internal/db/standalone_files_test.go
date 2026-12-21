package db

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Intteger157/singularity-mdm/server-windows/internal/testsupport"
)

func TestStandaloneMigratesFilesAndAdoptsExistingSchema(t *testing.T) {
	const schema = "it_standalone_files"
	database := testsupport.OpenSchema(t, schema)
	dsn := os.Getenv(testsupport.DatabaseURLEnv) + " search_path=" + schema
	ctx := context.Background()
	if err := BootstrapLegacySchema(ctx, dsn, "test-standalone-admin-password"); err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	path := filepath.Join(directory, "tenant-a", "config.txt")
	if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("existing config"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	exec := func(statement string) {
		t.Helper()
		if err := database.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	assert := func(query string, args ...any) {
		t.Helper()
		var ok bool
		if err := database.Raw(query, args...).Row().Scan(&ok); err != nil || !ok {
			t.Fatalf("assert %s: %v, %v", query, ok, err)
		}
	}
	exec(`
		DROP TABLE hmdm_schema_migrations;
		UPDATE customers SET filesdir='tenant-a' WHERE id=1;
		INSERT INTO customers (id, name, prefix, filesdir) VALUES (2, 'Other', 'other-', 'tenant-b');
		INSERT INTO uploadedfiles (id, customerid, filepath, devicepath, description, uploadtime)
		VALUES (90, 1, 'config.txt', '/original-path', 'existing', 123), (91, 2, 'config.txt', '/foreign', 'other', 124);
		INSERT INTO icons (customerid, fileid, name) VALUES (1, 90, 'existing reference');
		INSERT INTO configurationfiles
			(id, configurationid, fileid, filepath, devicepath, description, externalurl, remove, replacevariables)
		VALUES
			(41, 1, 90, 'config.txt', '/legacy-path', 'legacy', NULL, false, true),
			(42, 1, NULL, '', '/from-url', 'external', 'https://test.invalid/file', false, false),
			(43, 1, NULL, NULL, '/from-url', 'external', 'https://test.invalid/file', false, false),
			(44, 1, 90, NULL, '/override', NULL, NULL, false, false),
			(45, 1, NULL, NULL, '/remove-file', 'old removal', NULL, true, false),
			(46, 1, NULL, 'missing.txt', '/missing', 'old missing', NULL, true, false),
			(47, 1, 91, 'config.txt', '/foreign', 'foreign', NULL, false, false);
	`)
	if err := PrepareStandalone(ctx, dsn, directory, 5); err == nil || !strings.Contains(err.Error(), "configuration file 47") {
		t.Fatalf("cross-tenant catalog reference = %v, want rejection", err)
	}
	assert("SELECT count(*)=2 FROM uploadedfiles")
	assert("SELECT filepath='config.txt' FROM configurationfiles WHERE id=41")
	assert("SELECT to_regclass('hmdm_schema_migrations') IS NULL")
	exec("DELETE FROM configurationfiles WHERE id=47")
	exec(`INSERT INTO configurationfiles (id, configurationid, filepath, devicepath)
		VALUES (48, 1, 'missing.txt', '/required');`)
	if err := PrepareStandalone(ctx, dsn, directory, 5); err == nil || !strings.Contains(err.Error(), "configuration file 48") {
		t.Fatalf("missing required file = %v, want rejection", err)
	}
	exec("DELETE FROM configurationfiles WHERE id=48")
	for i := 0; i < 2; i++ {
		if err := PrepareStandalone(ctx, dsn, directory, 5); err != nil {
			t.Fatal(err)
		}
	}
	assert(`SELECT cf.filepath IS NULL AND cf.devicepath IS NULL AND f.customerid=1 AND f.filepath='config.txt'
		AND f.devicepath='/legacy-path' AND f.description='legacy' AND f.replacevariables AND f.uploadtime=?
		FROM configurationfiles cf JOIN uploadedfiles f ON f.id=cf.fileid WHERE cf.id=41`, info.ModTime().UnixMilli())
	assert(`SELECT count(DISTINCT cf.fileid)=1 AND count(*)=2 FROM configurationfiles cf
		JOIN uploadedfiles f ON f.id=cf.fileid WHERE cf.id IN (42,43) AND f.external
			AND f.externalurl='https://test.invalid/file' AND f.devicepath='/from-url'`)
	assert("SELECT fileid=90 AND devicepath='/override' FROM configurationfiles WHERE id=44")
	assert("SELECT fileid IS NULL AND devicepath='/remove-file' AND remove FROM configurationfiles WHERE id=45")
	assert(`SELECT cf.remove AND f.devicepath='/missing' FROM configurationfiles cf
		JOIN uploadedfiles f ON f.id=cf.fileid WHERE cf.id=46`)
	assert("SELECT uploadtime=123 AND devicepath='/original-path' FROM uploadedfiles WHERE id=90")
	assert("SELECT count(*)=1 FROM icons WHERE fileid=90")
	assert("SELECT count(*)=5 FROM uploadedfiles")
	assert("SELECT count(*)=1 AND min(version)=2 FROM hmdm_schema_migrations")
	if err := BootstrapLegacySchema(ctx, dsn, "new-admin-password"); err == nil || !strings.Contains(err.Error(), "empty schema") {
		t.Fatalf("bootstrap adopted schema = %v, want rejection", err)
	}
	if body, err := os.ReadFile(path); err != nil || string(body) != "existing config" {
		t.Fatalf("migration changed existing disk file: %v", err)
	}
}
