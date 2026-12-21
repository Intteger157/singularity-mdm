package handlers

import (
	"crypto/sha256"
	"encoding/base64"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestLegacyProvisioningLauncherDownload(t *testing.T) {
	base := &url.URL{Scheme: "https", Host: "mdm.example.test", Path: "/mdm"}
	customURL := base.String() + "/files/signed-launcher.apk"
	files := map[string][]byte{
		"signed mirror.apk": []byte("signed work build"),
		"stock.apk":         []byte("different launcher build"),
	}
	directory := t.TempDir()
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(directory, name), contents, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	digest := sha256.Sum256(files["signed mirror.apk"])
	hash := base64.RawURLEncoding.EncodeToString(digest[:])
	settings := LegacyProvisioning{Directory: directory}
	for _, tt := range []struct {
		name        string
		override    string
		expectedURL string
	}{
		{"selected version", "", customURL},
		{"local mirror", base.String() + "/files/signed%20mirror.apk", base.String() + "/files/signed%20mirror.apk"},
		{"external mirror", "https://mirror.example.test/launcher.apk", "https://mirror.example.test/launcher.apk"},
		{"different build", base.String() + "/files/stock.apk", ""},
		{"missing APK", base.String() + "/files/missing.apk", ""},
		{"invalid local path", base.String() + "/files/%2e%2e/stock.apk", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			config := legacyProvisioningConfig{APKURL: &customURL, APKHash: &hash, LauncherURL: &tt.override}
			download, checksum, err := settings.launcherDownload(nil, base, config)
			if tt.expectedURL == "" {
				if err == nil {
					t.Fatal("expected invalid launcher to be rejected")
				}
				return
			}
			if err != nil || download != tt.expectedURL || checksum != hash {
				t.Fatalf("got URL %q and checksum %q with error %v", download, checksum, err)
			}
		})
	}
}
