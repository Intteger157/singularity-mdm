package handlers

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLegacyMailFallsBackWhenTemplateIsUnavailable(t *testing.T) {
	directory := t.TempDir()
	root := filepath.Join(directory, "emails")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(directory, "outside.txt")
	if err := os.WriteFile(outside, []byte("outside template"), 0600); err != nil {
		t.Fatal(err)
	}
	mail := LegacyMail{Templates: LegacyMailTemplates{Directory: root}}
	fallback := legacyMailMessage{Subject: "Built-in subject", Body: "Plain text"}
	for _, path := range []string{"", "missing.txt", "../outside.txt", filepath.ToSlash(outside)} {
		if got := mail.render("en", path, path, fallback); got != fallback {
			t.Errorf("unexpected rendering for %q: %+v", path, got)
		}
	}
}
