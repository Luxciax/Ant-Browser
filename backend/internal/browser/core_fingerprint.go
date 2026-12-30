package browser

import (
	"ant-chrome/backend/internal/config"
	"ant-chrome/backend/internal/logger"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

type CoreFingerprintManifest struct {
	SchemaVersion      int                       `json:"schemaVersion"`
	Provider           string                    `json:"provider"`
	FingerprintBackend config.FingerprintBackend `json:"fingerprintBackend"`
	ChromiumVersion    string                    `json:"chromiumVersion,omitempty"`
	DetectedAt         string                    `json:"detectedAt"`
}

func coreManifestPath(corePath string) string {
	if info, err := os.Stat(corePath); err == nil && !info.IsDir() {
		corePath = filepath.Dir(corePath)
	}
	return filepath.Join(corePath, "ant-core.json")
}

func ReadCoreFingerprintManifest(corePath string) (CoreFingerprintManifest, bool) {
	var manifest CoreFingerprintManifest
	raw, err := os.ReadFile(coreManifestPath(corePath))
	if err != nil || json.Unmarshal(raw, &manifest) != nil || manifest.SchemaVersion != 1 || !manifest.FingerprintBackend.Valid() {
		return manifest, false
	}
	return manifest, true
}

func WriteCoreFingerprintManifest(corePath string, manifest CoreFingerprintManifest) error {
	manifest.SchemaVersion = 1
	if !manifest.FingerprintBackend.Valid() {
		return fmt.Errorf("invalid fingerprint backend")
	}
	if manifest.DetectedAt == "" {
		manifest.DetectedAt = time.Now().UTC().Format(time.RFC3339)
	}
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(coreManifestPath(corePath), append(raw, '\n'), 0600)
}

// Source attribution is limited to exact official GitHub release paths, never names.
func FingerprintBackendForDownload(source string) (config.FingerprintBackend, string) {
	parsed, err := url.Parse(source)
	if err != nil || !strings.EqualFold(parsed.Host, "github.com") || parsed.Scheme != "https" {
		return "", ""
	}
	path := strings.ToLower(parsed.Path)
	if strings.HasPrefix(path, "/clearcotelabs/clearcote-browser/releases/download/") {
		return config.FingerprintBackendClearcote, "clearcote"
	}
	if strings.HasPrefix(path, "/adryfish/fingerprint-chromium/releases/download/") {
		return config.FingerprintBackendFingerprintChromium, "fingerprint-chromium"
	}
	return "", ""
}

// Older probes only checked Clearcote and cached every other browser as unknown.
func (manifest CoreFingerprintManifest) NeedsBackendProbe() bool {
	return manifest.FingerprintBackend == config.FingerprintBackendGenericChromium && manifest.Provider == "unknown"
}

func (m *Manager) DetectCoreFingerprintBackend(corePath string) (config.FingerprintBackend, string) {
	absolute := m.ResolveRelativePath(corePath)
	if manifest, ok := ReadCoreFingerprintManifest(absolute); ok && !manifest.NeedsBackendProbe() {
		return manifest.FingerprintBackend, manifest.Provider
	}
	manifest, err := m.ForceDetectCoreFingerprintBackend(corePath)
	if err != nil {
		logger.New("Browser").Warn("内核自动探测失败，使用通用内核配置", logger.F("path", absolute), logger.F("error", err.Error()))
		return config.FingerprintBackendGenericChromium, "unknown"
	}
	if err := WriteCoreFingerprintManifest(absolute, manifest); err != nil {
		logger.New("Browser").Warn("保存内核探测结果失败", logger.F("error", err.Error()))
	}
	return manifest.FingerprintBackend, manifest.Provider
}

// ForceDetectCoreFingerprintBackend neither reads nor writes ant-core.json.
func (m *Manager) ForceDetectCoreFingerprintBackend(corePath string) (CoreFingerprintManifest, error) {
	if strings.TrimSpace(corePath) == "" {
		return CoreFingerprintManifest{}, fmt.Errorf("内核路径不能为空")
	}
	absolute := m.ResolveRelativePath(corePath)
	executable, _, ok := FindCoreExecutable(absolute)
	if !ok {
		return CoreFingerprintManifest{}, fmt.Errorf("未找到浏览器可执行文件")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	manifest, err := classifyCoreProbe(func(cpu int) (coreProbeValues, error) {
		var values coreProbeValues
		err := probeCoreValues(ctx, executable, m.ResolveRelativePath("data/core-probe"), cpu, &values)
		return values, err
	})
	manifest.ChromiumVersion = readCoreVersion(absolute)
	return manifest, err
}

type coreProbeValues struct {
	DeviceMemory        float64 `json:"deviceMemory"`
	MaxTouchPoints      int     `json:"maxTouchPoints"`
	HardwareConcurrency int     `json:"hardwareConcurrency"`
	SecureContext       bool    `json:"secureContext"`
}

func classifyCoreProbe(probe func(int) (coreProbeValues, error)) (CoreFingerprintManifest, error) {
	first, err := probe(6)
	if err != nil {
		return CoreFingerprintManifest{}, err
	}
	if first.DeviceMemory == 4 && first.MaxTouchPoints == 7 {
		return CoreFingerprintManifest{FingerprintBackend: config.FingerprintBackendClearcote, Provider: "clearcote-compatible"}, nil
	}
	// A stock browser on a six-thread host can match the first value by chance.
	if first.HardwareConcurrency == 6 {
		second, err := probe(12)
		if err != nil {
			return CoreFingerprintManifest{}, err
		}
		if second.HardwareConcurrency == 12 {
			return CoreFingerprintManifest{FingerprintBackend: config.FingerprintBackendFingerprintChromium, Provider: "fingerprint-chromium-compatible"}, nil
		}
	}
	return CoreFingerprintManifest{FingerprintBackend: config.FingerprintBackendGenericChromium, Provider: "generic-chromium"}, nil
}

// Probe uses its own process/profile and an OS-assigned debugging port. No user profile is opened.
func ProbeClearcoteCompatibility(ctx context.Context, executable, probeRoot string) error {
	var values coreProbeValues
	if err := probeCoreValues(ctx, executable, probeRoot, 6, &values); err != nil {
		return err
	}
	if values.DeviceMemory != 4 || values.MaxTouchPoints != 7 {
		return fmt.Errorf("native Clearcote overrides not detected: %+v", values)
	}
	return nil
}

func probeCoreValues(ctx context.Context, executable, probeRoot string, cpu int, values *coreProbeValues) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(probeRoot, 0700); err != nil {
		return err
	}
	directory, err := os.MkdirTemp(probeRoot, "probe-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(directory)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<!doctype html><title>Ant core probe</title>"))
	}), ReadHeaderTimeout: time.Second}
	go func() { _ = server.Serve(listener) }()
	defer server.Close()
	probeURL := "http://" + listener.Addr().String() + "/"
	cmd := exec.Command(executable, "--headless=new", "--no-first-run", "--no-default-browser-check", "--user-data-dir="+directory, "--remote-debugging-address=127.0.0.1", "--remote-debugging-port=0", "--fingerprint=54321", "--fingerprint-hardware-concurrency="+strconv.Itoa(cpu), "--fingerprint-device-memory=4", "--fingerprint-max-touch-points=7", probeURL)
	hideCoreProbeWindow(cmd)
	if err = cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	finished := false
	defer func() {
		if finished {
			return
		}
		select {
		case <-done:
			return
		case <-time.After(250 * time.Millisecond):
		}
		stopCoreProbeProcess(cmd)
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}()
	var port int
	for port == 0 {
		raw, readErr := os.ReadFile(filepath.Join(directory, "DevToolsActivePort"))
		if readErr == nil {
			port, _ = strconv.Atoi(strings.TrimSpace(strings.SplitN(string(raw), "\n", 2)[0]))
		}
		if port > 0 {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-done:
			finished = true
			return fmt.Errorf("probe exited: %v", err)
		case <-time.After(50 * time.Millisecond):
		}
	}
	client := &http.Client{Timeout: time.Second, Transport: &http.Transport{Proxy: nil}}
	defer client.CloseIdleConnections()
	var targets []struct {
		Type string `json:"type"`
		URL  string `json:"webSocketDebuggerUrl"`
	}
	for len(targets) == 0 {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/json/list", port), nil)
		response, requestErr := client.Do(req)
		if requestErr == nil {
			_ = json.NewDecoder(response.Body).Decode(&targets)
			response.Body.Close()
		}
		if len(targets) > 0 {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
	var socketURL string
	for _, target := range targets {
		if target.Type == "page" {
			socketURL = target.URL
			break
		}
	}
	if socketURL == "" {
		return fmt.Errorf("probe page unavailable")
	}
	socket, _, err := websocket.DefaultDialer.DialContext(ctx, socketURL, nil)
	if err != nil {
		return err
	}
	defer socket.Close()
	deadline, _ := ctx.Deadline()
	_ = socket.SetReadDeadline(deadline)
	_ = socket.SetWriteDeadline(deadline)
	evaluate := map[string]any{"id": 1, "method": "Runtime.evaluate", "params": map[string]any{"expression": "({hardwareConcurrency:navigator.hardwareConcurrency,deviceMemory:navigator.deviceMemory,maxTouchPoints:navigator.maxTouchPoints,secureContext:isSecureContext})", "returnByValue": true}}
	if err = socket.WriteJSON(evaluate); err != nil {
		return err
	}
	for {
		var message struct {
			ID     int `json:"id"`
			Result struct {
				Result struct {
					Value coreProbeValues `json:"value"`
				} `json:"result"`
			} `json:"result"`
		}
		if err = socket.ReadJSON(&message); err != nil {
			return err
		}
		if message.ID != 1 {
			continue
		}
		if !message.Result.Result.Value.SecureContext {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(50 * time.Millisecond):
			}
			if err = socket.WriteJSON(evaluate); err != nil {
				return err
			}
			continue
		}
		*values = message.Result.Result.Value
		_ = socket.WriteJSON(map[string]any{"id": 2, "method": "Browser.close"})
		return nil
	}
}
