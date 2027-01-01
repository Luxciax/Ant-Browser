package browser

import (
	"archive/tar"
	"archive/zip"
	"compress/bzip2"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ulikunitz/xz"
)

type CoreArchiveExtractLimits struct {
	MaxEntries           int
	MaxUncompressedBytes int64
	MaxSingleFileBytes   int64
}

var defaultCoreArchiveExtractLimits = CoreArchiveExtractLimits{
	MaxEntries:           100_000,
	MaxUncompressedBytes: 4 << 30, // 4 GiB
	MaxSingleFileBytes:   2 << 30, // 2 GiB
}

type archiveEntryMeta struct {
	Name string
}

type archiveProgress struct {
	index int
	total int
}

func SupportedCoreArchivePattern() string {
	return "*.zip;*.tar;*.tar.gz;*.tgz;*.tar.xz;*.txz;*.tar.bz2;*.tbz2"
}

func SupportedCoreArchiveDescription() string {
	return "支持 ZIP、TAR、TAR.GZ、TAR.XZ、TAR.BZ2"
}

func coreArchiveTempPattern(rawURL string) string {
	lowerName := strings.ToLower(strings.TrimSpace(rawURL))
	if parsed, err := filepathFromURLPath(lowerName); err == nil && parsed != "" {
		lowerName = parsed
	}
	for _, suffix := range coreArchiveSuffixes() {
		if strings.HasSuffix(lowerName, suffix) {
			return "download_*" + suffix
		}
	}
	return "download_*"
}

func filepathFromURLPath(raw string) (string, error) {
	parts := strings.SplitN(raw, "?", 2)
	parts = strings.SplitN(parts[0], "#", 2)
	return filepath.Base(parts[0]), nil
}

func extractCoreArchiveAndStripRoot(archivePath, dest string, progressCb func(int, string)) error {
	lower := strings.ToLower(archivePath)
	if strings.HasSuffix(lower, ".zip") {
		return extractZipArchiveAndStripRoot(archivePath, dest, progressCb)
	}
	if isTarArchivePath(lower) {
		return extractTarArchiveAndStripRoot(archivePath, dest, progressCb)
	}
	if err := extractZipArchiveAndStripRoot(archivePath, dest, progressCb); err == nil {
		return nil
	}
	return extractTarArchiveAndStripRoot(archivePath, dest, progressCb)
}

func ExtractCoreArchiveAndStripRootForImport(archivePath, dest string, progressCb func(int, string)) error {
	return extractCoreArchiveAndStripRoot(archivePath, dest, progressCb)
}

func extractZipArchiveAndStripRoot(archivePath, dest string, progressCb func(int, string)) error {
	limits := defaultCoreArchiveExtractLimits
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer reader.Close()

	if len(reader.File) == 0 {
		return fmt.Errorf("空的压缩包")
	}
	if limits.MaxEntries > 0 && len(reader.File) > limits.MaxEntries {
		return fmt.Errorf("压缩包条目数超过安全上限 (%d > %d)", len(reader.File), limits.MaxEntries)
	}
	metas := make([]archiveEntryMeta, 0, len(reader.File))
	for _, file := range reader.File {
		metas = append(metas, archiveEntryMeta{Name: file.Name})
	}
	rootPrefix, hasCommonRoot := detectCommonArchiveRoot(metas)
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}

	var totalWritten int64
	progress := archiveProgress{total: len(reader.File)}
	for _, file := range reader.File {
		progress.report(progressCb)
		cleanName := strippedArchiveName(file.Name, rootPrefix, hasCommonRoot)
		if cleanName == "" {
			continue
		}
		targetPath, err := safeArchiveTargetPath(dest, cleanName)
		if err != nil {
			return err
		}
		if file.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("压缩包包含不允许的符号链接: %s", cleanName)
		}
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(targetPath, file.Mode().Perm()); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
			return err
		}
		remaining := remainingArchiveBytes(limits, totalWritten)
		written, err := extractZipEntry(file, dest, targetPath, remaining)
		if err != nil {
			return err
		}
		totalWritten += written
	}
	progressCb(100, "解压完成！")
	return nil
}

func extractZipEntry(file *zip.File, dest, targetPath string, maxBytes int64) (int64, error) {
	rc, err := file.Open()
	if err != nil {
		return 0, fmt.Errorf("读取压缩包文件失败 %s: %w", file.Name, err)
	}
	defer rc.Close()
	return writeReaderToFileWithLimit(dest, targetPath, rc, file.Mode().Perm(), maxBytes)
}

func extractTarArchiveAndStripRoot(archivePath, dest string, progressCb func(int, string)) error {
	limits := defaultCoreArchiveExtractLimits
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}

	file, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer file.Close()
	stream, closeStream, err := tarStreamReader(archivePath, file)
	if err != nil {
		return err
	}
	defer closeStream()

	reader := tar.NewReader(stream)
	entryCount := 0
	var totalWritten int64
	topLevels := make(map[string]struct{})
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		entryCount++
		if limits.MaxEntries > 0 && entryCount > limits.MaxEntries {
			return fmt.Errorf("压缩包条目数超过安全上限 (%d)", limits.MaxEntries)
		}
		if entryCount == 1 || entryCount%50 == 0 {
			progressCb(0, fmt.Sprintf("正在解压文件 %d...", entryCount))
		}
		cleanName := strippedArchiveName(header.Name, "", false)
		if cleanName == "" {
			continue
		}
		if top := topLevelArchiveName(cleanName); top != "" {
			topLevels[top] = struct{}{}
		}
		targetPath, err := safeArchiveTargetPath(dest, cleanName)
		if err != nil {
			return err
		}
		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(targetPath, header.FileInfo().Mode().Perm()); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := validateArchiveSymlink(dest, targetPath, header.Linkname); err != nil {
				return fmt.Errorf("非法符号链接 %s -> %s: %w", cleanName, header.Linkname, err)
			}
			if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
				return err
			}
			if err := ensureParentWithinDest(dest, targetPath); err != nil {
				return err
			}
			_ = os.Remove(targetPath)
			if err := os.Symlink(header.Linkname, targetPath); err != nil {
				return fmt.Errorf("创建符号链接失败 %s: %w", cleanName, err)
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
				return err
			}
			remaining := remainingArchiveBytes(limits, totalWritten)
			written, err := writeReaderToFileWithLimit(dest, targetPath, reader, header.FileInfo().Mode().Perm(), remaining)
			if err != nil {
				return err
			}
			totalWritten += written
		}
	}
	if entryCount == 0 {
		return fmt.Errorf("空的压缩包")
	}
	if err := stripSingleExtractedRoot(dest, topLevels); err != nil {
		return err
	}
	progressCb(100, "解压完成！")
	return nil
}

func remainingArchiveBytes(limits CoreArchiveExtractLimits, totalWritten int64) int64 {
	var maxBytes int64
	if limits.MaxSingleFileBytes > 0 {
		maxBytes = limits.MaxSingleFileBytes
	}
	if limits.MaxUncompressedBytes > 0 {
		rem := limits.MaxUncompressedBytes - totalWritten
		if rem < 0 {
			rem = 0
		}
		if maxBytes == 0 || rem < maxBytes {
			maxBytes = rem
		}
	}
	return maxBytes
}

func validateArchiveSymlink(dest, targetPath, linkname string) error {
	trimmed := strings.TrimSpace(linkname)
	if trimmed == "" {
		return fmt.Errorf("符号链接目标为空")
	}
	if filepath.IsAbs(trimmed) || strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "\\") {
		return fmt.Errorf("不允许绝对路径符号链接")
	}
	destAbs, err := filepath.Abs(dest)
	if err != nil {
		return err
	}
	resolved := filepath.Clean(filepath.Join(filepath.Dir(targetPath), filepath.FromSlash(strings.ReplaceAll(trimmed, "\\", "/"))))
	resolvedAbs, err := filepath.Abs(resolved)
	if err != nil {
		return err
	}
	if resolvedAbs != destAbs && !strings.HasPrefix(resolvedAbs, destAbs+string(os.PathSeparator)) {
		return fmt.Errorf("符号链接目标越界")
	}
	return nil
}

func ensureParentWithinDest(dest, targetPath string) error {
	destReal, err := filepath.EvalSymlinks(dest)
	if err != nil {
		return fmt.Errorf("校验解压目标目录失败: %w", err)
	}
	parentReal, err := filepath.EvalSymlinks(filepath.Dir(targetPath))
	if err != nil {
		return fmt.Errorf("校验解压父目录失败: %w", err)
	}
	destReal = filepath.Clean(destReal)
	parentReal = filepath.Clean(parentReal)
	if parentReal != destReal && !strings.HasPrefix(parentReal, destReal+string(os.PathSeparator)) {
		return fmt.Errorf("解压路径通过符号链接逃逸目标目录: %s", targetPath)
	}
	return nil
}

func tarStreamReader(archivePath string, file *os.File) (io.Reader, func(), error) {
	lower := strings.ToLower(archivePath)
	switch {
	case strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz"):
		reader, err := gzip.NewReader(file)
		if err != nil {
			return nil, func() {}, err
		}
		return reader, func() { _ = reader.Close() }, nil
	case strings.HasSuffix(lower, ".tar.xz") || strings.HasSuffix(lower, ".txz"):
		reader, err := xz.NewReader(file)
		return reader, func() {}, err
	case strings.HasSuffix(lower, ".tar.bz2") || strings.HasSuffix(lower, ".tbz2"):
		return bzip2.NewReader(file), func() {}, nil
	case strings.HasSuffix(lower, ".tar"):
		return file, func() {}, nil
	default:
		return file, func() {}, nil
	}
}

func isTarArchivePath(path string) bool {
	for _, suffix := range coreArchiveSuffixes() {
		if suffix == ".zip" {
			continue
		}
		if strings.HasSuffix(path, suffix) {
			return true
		}
	}
	return false
}

func coreArchiveSuffixes() []string {
	return []string{".tar.gz", ".tar.xz", ".tar.bz2", ".tgz", ".txz", ".tbz2", ".zip", ".tar"}
}

func detectCommonArchiveRoot(entries []archiveEntryMeta) (string, bool) {
	var rootPrefix string
	for _, entry := range entries {
		cleanName := normalizeArchiveEntryName(entry.Name)
		parts := strings.SplitN(cleanName, "/", 2)
		if len(parts) == 0 || parts[0] == "" {
			continue
		}
		if rootPrefix == "" {
			rootPrefix = parts[0] + "/"
			continue
		}
		if !strings.HasPrefix(cleanName, rootPrefix) && cleanName != strings.TrimSuffix(rootPrefix, "/") {
			return "", false
		}
	}
	return rootPrefix, rootPrefix != ""
}

func strippedArchiveName(name string, rootPrefix string, hasCommonRoot bool) string {
	cleanName := normalizeArchiveEntryName(name)
	if hasCommonRoot {
		if cleanName == rootPrefix || cleanName == strings.TrimSuffix(rootPrefix, "/") {
			return ""
		}
		cleanName = strings.TrimPrefix(cleanName, rootPrefix)
	}
	if cleanName == "" || cleanName == "." || cleanName == "/" {
		return ""
	}
	return cleanName
}

func topLevelArchiveName(name string) string {
	cleanName := normalizeArchiveEntryName(name)
	if cleanName == "" || cleanName == "." {
		return ""
	}
	parts := strings.SplitN(cleanName, "/", 2)
	if len(parts) == 0 {
		return ""
	}
	return parts[0]
}

func stripSingleExtractedRoot(dest string, topLevels map[string]struct{}) error {
	if len(topLevels) != 1 {
		return nil
	}
	var rootName string
	for name := range topLevels {
		rootName = name
	}
	rootPath, err := safeArchiveTargetPath(dest, rootName)
	if err != nil {
		return err
	}
	info, err := os.Stat(rootPath)
	if err != nil || !info.IsDir() {
		return nil
	}
	entries, err := os.ReadDir(rootPath)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		source := filepath.Join(rootPath, entry.Name())
		target := filepath.Join(dest, entry.Name())
		if _, err := os.Stat(target); err == nil {
			return fmt.Errorf("剥离顶层目录失败，目标已存在: %s", target)
		} else if err != nil && !os.IsNotExist(err) {
			return err
		}
		if err := os.Rename(source, target); err != nil {
			return err
		}
	}
	return os.Remove(rootPath)
}

func normalizeArchiveEntryName(name string) string {
	cleanName := filepath.ToSlash(strings.TrimSpace(name))
	cleanName = strings.TrimPrefix(cleanName, "/")
	return filepath.ToSlash(filepath.Clean(cleanName))
}

func safeArchiveTargetPath(dest, cleanName string) (string, error) {
	if cleanName == "." || strings.HasPrefix(cleanName, "../") || cleanName == ".." || filepath.IsAbs(cleanName) {
		return "", fmt.Errorf("非法文件路径: %s", cleanName)
	}
	targetPath := filepath.Join(dest, filepath.FromSlash(cleanName))
	destClean := filepath.Clean(dest)
	targetClean := filepath.Clean(targetPath)
	if targetClean != destClean && !strings.HasPrefix(targetClean, destClean+string(os.PathSeparator)) {
		return "", fmt.Errorf("非法文件路径: %s", cleanName)
	}
	return targetPath, nil
}

func writeReaderToFile(targetPath string, reader io.Reader, mode os.FileMode) error {
	_, err := writeReaderToFileWithLimit(filepath.Dir(targetPath), targetPath, reader, mode, 0)
	return err
}

func writeReaderToFileWithLimit(dest, targetPath string, reader io.Reader, mode os.FileMode, maxBytes int64) (int64, error) {
	if err := ensureParentWithinDest(dest, targetPath); err != nil {
		return 0, err
	}
	if info, err := os.Lstat(targetPath); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return 0, fmt.Errorf("目标文件为符号链接，拒绝覆盖写入: %s", targetPath)
	}
	outFile, err := os.OpenFile(targetPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return 0, fmt.Errorf("打开解压文件写入失败 %s: %w", targetPath, err)
	}
	src := reader
	if maxBytes > 0 {
		src = io.LimitReader(reader, maxBytes+1)
	}
	written, copyErr := io.Copy(outFile, src)
	closeErr := outFile.Close()
	if copyErr != nil {
		_ = os.Remove(targetPath)
		return 0, fmt.Errorf("写入文件流失败 %s: %w", targetPath, copyErr)
	}
	if maxBytes > 0 && written > maxBytes {
		_ = os.Remove(targetPath)
		return 0, fmt.Errorf("解压文件体积超过安全上限 (%d bytes): %s", maxBytes, targetPath)
	}
	return written, closeErr
}

func (p *archiveProgress) report(progressCb func(int, string)) {
	p.index++
	if p.total <= 0 {
		progressCb(0, "正在解压...")
		return
	}
	percent := int((float64(p.index-1) / float64(p.total)) * 100)
	if p.index == 1 || p.index%50 == 0 {
		progressCb(percent, fmt.Sprintf("正在解压文件 %d / %d...", p.index, p.total))
	}
}
