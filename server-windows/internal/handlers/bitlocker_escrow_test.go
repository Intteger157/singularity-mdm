package handlers

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestBitLockerEscrowBindsCiphertextToDevice(t *testing.T) {
	t.Setenv("WINDOWS_BITLOCKER_ESCROW_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	original := "111111-222222-333333-444444-555555-666666-777777-888888"
	sealed, err := sealBitLockerRecovery("device-a", original)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sealed, original) {
		t.Fatal("escrow contains plaintext")
	}
	opened, err := openBitLockerRecovery("device-a", sealed)
	if err != nil || opened != original {
		t.Fatalf("escrow round trip failed: %v", err)
	}
	if _, err := openBitLockerRecovery("device-b", sealed); err == nil {
		t.Fatal("recovery key was accepted for a different device")
	}
}
