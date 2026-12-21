package legacyfiles

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Intteger157/singularity-mdm/server-windows/internal/testsupport"
)

func TestScanLegacyFileCatalog(t *testing.T) {
	database := testsupport.OpenSchema(t, "it_android_file_scan")
	exec := func(stmt string) {
		t.Helper()
		if err := database.Exec(stmt).Error; err != nil {
			t.Fatal(err)
		}
	}
	assert := func(stmt string, args ...any) {
		t.Helper()
		var ok bool
		if err := database.Raw(stmt, args...).Row().Scan(&ok); err != nil || !ok {
			t.Fatalf("assert %s: %v, %v", stmt, ok, err)
		}
	}
	exec(`
		CREATE TABLE customers (id int PRIMARY KEY, filesdir text, master bool DEFAULT false);
		CREATE TABLE uploadedfiles (id serial PRIMARY KEY, customerid int, filepath text, uploadtime bigint,
			description text, external bool NOT NULL DEFAULT false);
		INSERT INTO customers VALUES (1, '', false);
		INSERT INTO uploadedfiles (customerid, filepath, uploadtime, description)
			VALUES (1, 'config/policy.xml', 0, 'keep metadata'), (1, 'missing.txt', 12, 'keep missing');
	`)
	root := t.TempDir()
	write := func(name string) string {
		t.Helper()
		filename := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
		return filename
	}
	policy := write("config/policy.xml")
	for _, name := range []string{"config/new.txt", "launcher.APK", "split.xapk", "apps/windows.msi",
		"files/policy.ps1", "singularity-autopilot/agent.json", ".hmdm-write-tmp", ".hidden/hidden.txt"} {
		write(name)
	}
	// Symlink-based imports must be ignored where the test host permits creating them.
	_ = os.Symlink(policy, filepath.Join(root, "symlink.txt"))
	scan := func() {
		t.Helper()
		if err := scanFiles(context.Background(), database, root); err != nil {
			t.Fatal(err)
		}
	}
	scan()
	scan()
	assert("SELECT count(*)=3 FROM uploadedfiles")
	assert("SELECT count(*)=1 FROM uploadedfiles WHERE filepath='config/new.txt' AND customerid=1")
	assert("SELECT uploadtime=12 FROM uploadedfiles WHERE filepath='missing.txt' AND customerid=1")
	edited := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	if err := os.Chtimes(policy, edited, edited); err != nil {
		t.Fatal(err)
	}
	scan()
	assert("SELECT uploadtime=? AND description='keep metadata' FROM uploadedfiles WHERE filepath='config/policy.xml'", edited.UnixMilli())

	exec(`INSERT INTO customers VALUES (2, 'tenant-b', false), (3, 'admin', true);
		UPDATE customers SET filesdir='tenant-a' WHERE id=1;`)
	for _, name := range []string{"tenant-a/isolated.txt", "tenant-b/isolated.txt", "admin/untouched.txt", "root-only.txt"} {
		write(name)
	}
	scan()
	assert("SELECT count(*)=2 AND min(customerid)=1 AND max(customerid)=2 FROM uploadedfiles WHERE filepath='isolated.txt'")
	assert("SELECT count(*)=0 FROM uploadedfiles WHERE filepath IN ('untouched.txt','root-only.txt')")
	exec("INSERT INTO customers VALUES (4, 'tenant-a/nested', false)")
	write("tenant-a/nested/across-tenant.txt")
	if err := scanFiles(context.Background(), database, root); err == nil {
		t.Fatal("overlapping tenant directories were accepted")
	}
	assert("SELECT count(*)=0 FROM uploadedfiles WHERE filepath LIKE '%across-tenant.txt'")
}
