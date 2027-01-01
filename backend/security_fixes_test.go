package backend

import (
	"ant-chrome/backend/internal/config"
	"net"
	"path/filepath"
	"testing"
)

func TestLaunchArgPolicyStripsSingleDashAndSlashPrefixes(t *testing.T) {
	input := []string{
		"-gpu-launcher=calc.exe",
		"/gpu-launcher=powershell.exe",
		"-no-sandbox",
		"/no-sandbox",
		"--disable-web-security",
		"--disable-gpu-sandbox",
		"--disable-setuid-sandbox",
		"--ppapi-plugin-launcher=evil",
		"/nacl-loader-cmd-prefix=evil",
		"--lang=en-US",
		"--window-size=1280,800",
	}
	sanitized, removed := sanitizeManagedLaunchArgs(input)
	if len(sanitized) != 2 || sanitized[0] != "--lang=en-US" || sanitized[1] != "--window-size=1280,800" {
		t.Fatalf("unexpected sanitized args: %v", sanitized)
	}
	if len(removed) < 7 {
		t.Fatalf("expected denied args to be removed, got: %v", removed)
	}
}

func TestSanitizeBackupCoreIDAndRuntimeRootEnforcement(t *testing.T) {
	cases := []struct {
		in   string
		idx  int
		want string
	}{
		{"core-1", 0, "core-1"},
		{"chrome_130.0", 1, "chrome_130.0"},
		{"../escape", 2, "core-03"},
		{"a/b", 3, "core-04"},
		{"a\\b", 4, "core-05"},
		{"..", 5, "core-06"},
		{".", 6, "core-07"},
	}
	for _, tc := range cases {
		if got := sanitizeBackupCoreID(tc.in, tc.idx); got != tc.want {
			t.Fatalf("sanitizeBackupCoreID(%q, %d) = %q, want %q", tc.in, tc.idx, got, tc.want)
		}
	}

	root := t.TempDir()
	appRoot := filepath.Join(root, "app")
	outside := filepath.Join(root, "outside", "evil-core")
	app := &App{appRoot: appRoot, config: config.DefaultConfig()}

	if got := app.backupNormalizeImportedRuntimePath(outside, outside); got != "" {
		t.Fatalf("expected outside fallback to be rejected, got %q", got)
	}

	cfg := config.DefaultConfig()
	cfg.Browser.Cores = []config.BrowserCore{
		{CoreId: "../evil", CorePath: outside},
		{CoreId: "safe", CorePath: "custom-core"},
	}
	targets := app.backupCollectExternalCoreTargets(cfg)
	if len(targets) != 1 || targets[0].CoreId != "safe" {
		t.Fatalf("expected only safe target within runtime root, got %+v", targets)
	}
}

func TestDisallowedObservationIPBlocksCGNATAndNAT64(t *testing.T) {
	blocked := []string{
		"127.0.0.1",
		"10.0.0.1",
		"100.64.0.1",
		"100.127.255.254",
		"64:ff9b::192.0.2.1",
		"64:ff9b:1::1",
		"::ffff:127.0.0.1",
		"::ffff:100.64.1.2",
	}
	for _, raw := range blocked {
		ip := net.ParseIP(raw)
		if !disallowedObservationIP(ip) {
			t.Fatalf("expected %s to be disallowed", raw)
		}
	}
	allowed := []string{
		"1.1.1.1",
		"8.8.8.8",
		"2606:4700:4700::1111",
	}
	for _, raw := range allowed {
		ip := net.ParseIP(raw)
		if disallowedObservationIP(ip) {
			t.Fatalf("expected %s to be allowed", raw)
		}
	}
}
