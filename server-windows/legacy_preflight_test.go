package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckLegacyTomcatAuth(t *testing.T) {
	tests := []struct {
		name, xml, errorText string
	}{
		{name: "default", xml: `<Context><!-- <Parameter name="auth.class" value="Ldap"/> --></Context>`},
		{name: "local", xml: `<Context><Parameter value="Local" name="auth.class"/></Context>`},
		{name: "external", xml: `<Context><Parameter name="auth.class" value="Ldap"/></Context>`, errorText: "requires review"},
		{name: "unresolved", xml: `<Context><Parameter name="auth.class" value="${AUTH_CLASS}"/></Context>`, errorText: "requires review"},
		{name: "duplicate", xml: `<Context><Parameter name="auth.class" value="Local"/><Parameter name="auth.class" value="Local"/></Context>`, errorText: "requires review"},
		{name: "malformed", xml: `<Context><Parameter name="auth.class"`, errorText: "cannot parse"},
		{name: "missing", errorText: "cannot open"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "ROOT.xml")
			if tt.xml != "" {
				if err := os.WriteFile(path, []byte(tt.xml), 0600); err != nil {
					t.Fatal(err)
				}
			}
			err := checkLegacyTomcatAuth(path)
			if tt.errorText == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tt.errorText) {
				t.Fatalf("got %v, want %q", err, tt.errorText)
			}
		})
	}
}
