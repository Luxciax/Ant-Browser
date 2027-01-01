package browser

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractTarRejectsEscapingAndAbsoluteSymlinks(t *testing.T) {
	for _, tc := range []struct {
		name     string
		linkname string
	}{
		{"absolute", "/etc/passwd"},
		{"relative-escape", "../../outside.txt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			tarPath := filepath.Join(root, "malicious.tar")
			var buf bytes.Buffer
			tw := tar.NewWriter(&buf)
			if err := tw.WriteHeader(&tar.Header{
				Name:     "sub/link",
				Typeflag: tar.TypeSymlink,
				Linkname: tc.linkname,
				Mode:     0o777,
			}); err != nil {
				t.Fatal(err)
			}
			if err := tw.Close(); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(tarPath, buf.Bytes(), 0o644); err != nil {
				t.Fatal(err)
			}
			err := extractTarArchiveAndStripRoot(tarPath, filepath.Join(root, "dest"), func(int, string) {})
			if err == nil {
				t.Fatalf("expected symlink %q to be rejected", tc.linkname)
			}
		})
	}
}

func TestExtractZipAndTarEnforceByteAndEntryLimits(t *testing.T) {
	prev := defaultCoreArchiveExtractLimits
	defaultCoreArchiveExtractLimits = CoreArchiveExtractLimits{
		MaxEntries:           2,
		MaxUncompressedBytes: 16,
		MaxSingleFileBytes:   16,
	}
	t.Cleanup(func() { defaultCoreArchiveExtractLimits = prev })

	root := t.TempDir()
	// Oversized zip
	zipPath := filepath.Join(root, "big.zip")
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	f, err := zw.Create("root/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("012345678901234567890")); err != nil {
		t.Fatal(err)
	}
	_ = zw.Close()
	if err := os.WriteFile(zipPath, zbuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := extractZipArchiveAndStripRoot(zipPath, filepath.Join(root, "zdest"), func(int, string) {}); err == nil {
		t.Fatal("expected zip extraction to reject oversized file")
	}

	// Too many entries in tar
	tarPath := filepath.Join(root, "many.tar")
	var tbuf bytes.Buffer
	tw := tar.NewWriter(&tbuf)
	for _, name := range []string{"1.txt", "2.txt", "3.txt"} {
		body := []byte("a")
		_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body))})
		_, _ = tw.Write(body)
	}
	_ = tw.Close()
	if err := os.WriteFile(tarPath, tbuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := extractTarArchiveAndStripRoot(tarPath, filepath.Join(root, "tdest"), func(int, string) {}); err == nil {
		t.Fatal("expected tar extraction to reject too many entries")
	}
}
