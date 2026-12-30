package backend

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

var allowedBrowserStartURLSchemes = map[string]struct{}{
	"http":   {},
	"https":  {},
	"about":  {},
	"chrome": {},
}

func ValidateBrowserStartURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if strings.EqualFold(raw, fingerprintCheckBookmarkURL) {
		return nil
	}
	if raw == "" {
		return fmt.Errorf("启动地址不能为空")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("启动地址格式无效: %w", err)
	}
	scheme := strings.ToLower(strings.TrimSpace(parsed.Scheme))
	if _, ok := allowedBrowserStartURLSchemes[scheme]; !ok {
		return fmt.Errorf("不允许的启动地址协议 %q，仅支持 http/https/about/chrome", scheme)
	}
	if (scheme == "http" || scheme == "https") && strings.TrimSpace(parsed.Hostname()) == "" {
		return fmt.Errorf("%s 启动地址缺少主机名", scheme)
	}
	return nil
}

func (a *App) validateBrowserStartURL(raw string) error {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err == nil && u.Scheme == "file" && a != nil {
		profile := filepath.Base(filepath.Dir(u.Path))
		if safeFingerprintCheckProfilePath(profile) == profile {
			root := a.resolveAppPath("data/fingerprint-check")
			page := filepath.Join(root, profile, "index.html")
			expected, _, _ := strings.Cut(fingerprintCheckPageFileURL(page, profile, false), "?")
			actual, _, _ := strings.Cut(raw, "?")
			if actual == expected && managedFingerprintPageExists(root, profile) {
				return nil
			}
		}
	}
	return ValidateBrowserStartURL(raw)
}

func managedFingerprintPageExists(root, profile string) bool {
	for _, path := range []string{root, filepath.Join(root, profile)} {
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return false
		}
	}
	info, err := os.Lstat(filepath.Join(root, profile, "index.html"))
	return err == nil && info.Mode().IsRegular()
}

func (a *App) validateBrowserStartURLs(items []string) error {
	for _, item := range normalizeNonEmptyStrings(items) {
		if err := a.validateBrowserStartURL(item); err != nil {
			return fmt.Errorf("启动地址 %q 无效: %w", item, err)
		}
	}
	return nil
}
