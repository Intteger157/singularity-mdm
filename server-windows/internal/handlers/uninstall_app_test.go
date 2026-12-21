package handlers

import "testing"

func TestUninstallAppPayload(t *testing.T) {
	const command = `{"appName":"Example","appVersion":"1.0","uninstallString":"C:\\Example\\uninstall.exe"}`
	for _, raw := range []string{command, command[:len(command)-1] + `,"uninstallerSha256":"obsolete"}`} {
		if got, ok := parseUninstallAppPayload(raw); !ok || got != command {
			t.Errorf("unexpected uninstall payload %q, valid=%v", got, ok)
		}
	}
	for _, raw := range []string{`{}`, `{"appName":"App"}`, `{"appName":" ","uninstallString":"x"}`, `null`} {
		if _, ok := parseUninstallAppPayload(raw); ok {
			t.Errorf("accepted invalid payload %q", raw)
		}
	}
}
