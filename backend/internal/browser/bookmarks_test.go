package browser

import (
	"ant-chrome/backend/internal/config"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplaceBookmarkURLUpdatesExistingBookmark(t *testing.T) {
	userDataDir := t.TempDir()
	oldURL := "ant://fingerprint-check"
	newURL := "file:///tmp/fingerprint-check/index.html?profileId=profile-123"

	if err := EnsureDefaultBookmarks(userDataDir, []config.BrowserBookmark{{Name: "指纹检测", URL: oldURL}}); err != nil {
		t.Fatalf("EnsureDefaultBookmarks error = %v", err)
	}
	changed, err := ReplaceBookmarkURL(userDataDir, oldURL, newURL)
	if err != nil {
		t.Fatalf("ReplaceBookmarkURL error = %v", err)
	}
	if !changed {
		t.Fatalf("changed = false, want true")
	}

	data, err := os.ReadFile(filepath.Join(userDataDir, "Default", "Bookmarks"))
	if err != nil {
		t.Fatalf("read bookmarks error = %v", err)
	}
	content := string(data)
	if strings.Contains(content, oldURL) {
		t.Fatalf("bookmarks still contains old URL: %s", content)
	}
	if !strings.Contains(content, newURL) {
		t.Fatalf("bookmarks missing new URL: %s", content)
	}
}

func TestUpgradePreservesBookmarks(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "Default", "Bookmarks")
	add := func(url string) error {
		return EnsureDefaultBookmarks(root, []config.BrowserBookmark{{Name: "old", URL: url}})
	}
	if err := add("https://old.test"); err != nil {
		t.Fatal(err)
	}
	if err := add("https://new.test"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "https://old.test") {
		t.Fatal("lost bookmark", err)
	}
	for _, broken := range []string{"{", "null", `{"roots":{"bookmark_bar":{"children":"unknown"}}}`} {
		if err := os.WriteFile(path, []byte(broken), 0600); err != nil {
			t.Fatal(err)
		}
		if add("https://new.test") == nil {
			t.Fatal("unknown format accepted")
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != broken {
			t.Fatal("bookmark file changed", err)
		}
	}
}
