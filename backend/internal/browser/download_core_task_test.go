package browser

import (
	"ant-chrome/backend/internal/config"
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplaceCoreDirectoryRestoresOriginalWhenCommitFails(t *testing.T) {
	root := t.TempDir()
	targetDir := filepath.Join(root, "core")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(targetDir, "marker.txt"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := replaceCoreDirectory(targetDir, filepath.Join(root, "missing-staging"), true)
	if err == nil {
		t.Fatal("replaceCoreDirectory returned nil error for missing staging directory")
	}
	if strings.Contains(err.Error(), "CORE_ROLLBACK_FAILED") {
		t.Fatalf("rollback unexpectedly failed: %v", err)
	}
	marker, readErr := os.ReadFile(filepath.Join(targetDir, "marker.txt"))
	if readErr != nil {
		t.Fatalf("original core directory was not restored: %v", readErr)
	}
	if string(marker) != "old" {
		t.Fatalf("restored marker = %q, want old", marker)
	}
}

func TestRestoreCoreDirectoryBackupReportsFailure(t *testing.T) {
	root := t.TempDir()
	err := restoreCoreDirectoryBackup(filepath.Join(root, "missing-backup"), filepath.Join(root, "core"))
	if err == nil || !strings.Contains(err.Error(), "恢复旧内核目录失败") {
		t.Fatalf("restore error = %v, want explicit rollback failure", err)
	}
}

func TestCoreDownloadArchiveLifecycle(t *testing.T) {
	for _, stage := range []string{"download", "partial", "extract", "validate", "replace", "save", "done"} {
		t.Run(stage, func(t *testing.T) {
			root := t.TempDir()
			m := NewManager(config.DefaultConfig(), root)
			m.Config.Browser.Cores = nil
			target := m.ResolveRelativePath(filepath.Join("chrome", "demo"))
			var last DownloadProgress
			m.EventEmitter = func(_ string, data ...interface{}) { last = data[0].(DownloadProgress) }
			var payload bytes.Buffer
			z := zip.NewWriter(&payload)
			name := CoreExecutableCandidates()[0]
			if stage == "validate" {
				name = "readme.txt"
			}
			header := &zip.FileHeader{Name: "root/" + name}
			header.SetMode(0755)
			w, err := z.CreateHeader(header)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = w.Write([]byte("stub")); err != nil {
				t.Fatal(err)
			}
			if err = z.Close(); err != nil {
				t.Fatal(err)
			}
			if stage == "extract" {
				payload.Reset()
				payload.WriteString("invalid zip")
			}
			if stage == "save" {
				if err := os.Mkdir(m.ResolveRelativePath("config.yaml"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if stage == "download" {
					http.Error(w, "unavailable", 503)
					return
				}
				if stage == "partial" {
					if r.Header.Get("Range") == "bytes=0-0" {
						w.Header().Set("Content-Range", "bytes 0-0/128")
						w.WriteHeader(http.StatusPartialContent)
						_, _ = w.Write([]byte("x"))
						return
					}
					http.Error(w, "range failed", 502)
					return
				}
				if stage == "replace" {
					if err := os.MkdirAll(target, 0700); err != nil {
						t.Error(err)
					}
				}
				_, _ = w.Write(payload.Bytes())
			}))
			defer server.Close()
			m.DownloadAndExtractCore(context.Background(), "demo", server.URL+"/core.zip", "direct://")
			if last.TargetDir != target {
				t.Fatalf("wrong target: %+v", last)
			}
			archives, err := filepath.Glob(filepath.Join(filepath.Dir(target), "*.zip"))
			if err != nil {
				t.Fatal(err)
			}
			if stage == "done" || stage == "download" || stage == "partial" {
				want := "done"
				if stage != "done" {
					want = "error"
				}
				if last.Phase != want || last.SavedArchivePath != "" || len(archives) != 0 {
					t.Fatalf("%+v archives=%v", last, archives)
				}
				return
			}
			prefix := map[string]string{"extract": "解压失败", "validate": "解压后未找到", "replace": "替换内核目录失败", "save": "保存配置入库失败"}[stage]
			if last.Phase != "error" || !strings.Contains(last.Message, prefix) || len(archives) != 1 || last.SavedArchivePath != archives[0] || !strings.Contains(last.Message, archives[0]) {
				t.Fatalf("%+v archives=%v", last, archives)
			}
			got, err := os.ReadFile(last.SavedArchivePath)
			if err != nil || !bytes.Equal(got, payload.Bytes()) {
				t.Fatalf("archive changed: %v", err)
			}
		})
	}
}
