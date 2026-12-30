package backend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateBrowserStartURL(t *testing.T) {
	tests := []struct {
		url   string
		valid bool
	}{
		{"https://example.com/path", true},
		{"http://127.0.0.1:9222/", true},
		{"about:blank", true},
		{"chrome://version", true},
		{"javascript:alert(1)", false},
		{"vbscript:msgbox(1)", false},
		{"data:text/html,<script>alert(1)</script>", false},
		{"file:///C:/Windows/System32/drivers/etc/hosts", false},
		{"example.com", false},
		{"https:///missing-host", false},
	}
	for _, test := range tests {
		err := ValidateBrowserStartURL(test.url)
		if test.valid && err != nil {
			t.Errorf("ValidateBrowserStartURL(%q) error = %v", test.url, err)
		}
		if !test.valid && err == nil {
			t.Errorf("ValidateBrowserStartURL(%q) returned nil, want rejection", test.url)
		}
	}
}

func TestManagedFingerprintStartURL(t *testing.T) {
	a := NewApp(t.TempDir())
	page := a.resolveAppPath("data/fingerprint-check/p_1/index.html")
	if err := os.MkdirAll(filepath.Dir(page), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(page, []byte("page"), 0600); err != nil {
		t.Fatal(err)
	}
	valid := fingerprintCheckPageFileURL(page, "p_1", true)
	if err := a.validateBrowserStartURLs([]string{fingerprintCheckBookmarkURL, valid}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"ant://other", fingerprintCheckBookmarkURL + "/x", strings.Replace(valid, "file:///", "file://server/", 1), strings.Replace(valid, "p_1/", "p_1/../p_1/", 1), strings.Replace(valid, "index.html", "other.html", 1)} {
		if a.validateBrowserStartURL(bad) == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	if NewApp(t.TempDir()).validateBrowserStartURL(valid) == nil {
		t.Fatal("accepted another app root")
	}
}
