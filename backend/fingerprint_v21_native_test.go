package backend

import (
	"ant-chrome/backend/internal/browser"
	"ant-chrome/backend/internal/config"
	"ant-chrome/backend/internal/persona"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const antSWProbeJS = `
self.addEventListener('install', function() { self.skipWaiting(); });
self.addEventListener('activate', function(event) { event.waitUntil(self.clients.claim()); });
self.addEventListener('message', function(event) {
  if (!event.data || event.data.type !== 'ant-fp-probe' || !event.ports || !event.ports[0]) return;
  event.ports[0].postMessage({
    applicable: true,
    executed: true,
    language: navigator.language || '',
    languages: Array.prototype.slice.call(navigator.languages || []),
    timezone: (Intl.DateTimeFormat().resolvedOptions() || {}).timeZone || '',
    hardwareConcurrency: navigator.hardwareConcurrency || 0,
    platform: navigator.platform || '',
    userAgent: navigator.userAgent || ''
  });
});
`

func startControlledFiveContextServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/ant-sw-probe.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Service-Worker-Allowed", "/")
		_, _ = w.Write([]byte(antSWProbeJS))
	})
	mux.HandleFunc("/headers", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"userAgent":       r.Header.Get("User-Agent"),
			"acceptLanguage":  r.Header.Get("Accept-Language"),
			"secChUa":         r.Header.Get("Sec-CH-UA"),
			"secChUaPlatform": r.Header.Get("Sec-CH-UA-Platform"),
		})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><meta charset="utf-8"><title>Ant v2.1 5-Context Probe</title></head><body>ok</body></html>`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func launchRealKernelAndProbe(t *testing.T, chromePath string, userDataDir string, launchArgs []string, targetURL string) (BrowserFingerprintRuntimeInfo, map[string]any) {
	t.Helper()
	port, err := nextAvailablePort()
	if err != nil {
		t.Fatalf("nextAvailablePort failed: %v", err)
	}
	args := []string{
		fmt.Sprintf("--user-data-dir=%s", userDataDir),
		fmt.Sprintf("--remote-debugging-port=%d", port),
		"--headless=new",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-background-networking",
		"--disable-component-update",
	}
	args = append(args, launchArgs...)
	args = append(args, targetURL)

	cmd := exec.Command(chromePath, args...)
	cmd.Dir = filepath.Dir(chromePath)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start chrome (%s) failed: %v", chromePath, err)
	}
	defer func() {
		_ = tryCloseBrowserViaCDP(port, 3*time.Second)
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}()

	deadline := time.Now().Add(15 * time.Second)
	ready := false
	for time.Now().Before(deadline) {
		if canConnectDebugPort(port, 250*time.Millisecond) {
			if evalRes, evalErr := cdpCall(port, "Runtime.evaluate", map[string]any{
				"expression":    fmt.Sprintf("location.href.indexOf(%q) === 0 && document.readyState === 'complete' && window.isSecureContext === true", strings.TrimSuffix(targetURL, "/")),
				"returnByValue": true,
			}); evalErr == nil {
				if v, ok := evalRes["result"].(map[string]any); ok {
					if b, ok := v["value"].(bool); ok && b {
						ready = true
						break
					}
				}
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	if !ready {
		t.Fatalf("chrome debug port %d did not become ready in time", port)
	}

	rt, err := evaluateBrowserFingerprintRuntime(port)
	if err != nil {
		t.Fatalf("evaluateBrowserFingerprintRuntime failed: %v", err)
	}

	// Extra v2.1 probe: HTTP headers vs JS consistency + storage quota + native code check
	extraExpr := `(async function() {
		var hdr = await fetch('/headers').then(function(r) { return r.json(); });
		var quota = 0;
		try { var est = await navigator.storage.estimate(); quota = est.quota || 0; } catch(e) {}
		var gl = document.createElement('canvas').getContext('webgl');
		var maxTex = gl ? gl.getParameter(gl.MAX_TEXTURE_SIZE) : 0;
		var nativeCanvas = Function.prototype.toString.call(HTMLCanvasElement.prototype.toDataURL).indexOf('[native code]') >= 0;
		var highEntropy = {};
		try {
			if (navigator.userAgentData && navigator.userAgentData.getHighEntropyValues) {
				highEntropy = await navigator.userAgentData.getHighEntropyValues(['platform','platformVersion','architecture','bitness','fullVersionList','uaFullVersion']);
			}
		} catch(e) {}
		return JSON.stringify({headers: hdr, quota: quota, maxTextureSize: maxTex, nativeCanvas: nativeCanvas, highEntropy: highEntropy});
	})()`
	extraRaw, err := cdpCall(port, "Runtime.evaluate", map[string]any{
		"expression":    extraExpr,
		"returnByValue": true,
		"awaitPromise":  true,
		"timeout":       4000,
	})
	if err != nil {
		t.Fatalf("extra probe failed: %v", err)
	}
	extraStr, _ := nestedString(extraRaw, "result", "value")
	var extra map[string]any
	_ = json.Unmarshal([]byte(extraStr), &extra)
	return rt, extra
}

func TestV21NativeDualKernelRealTemplatesAndFiveContexts(t *testing.T) {
	clearBinary := strings.TrimSpace(os.Getenv("ANT_TEST_CLEARCOTE"))
	fpBinary := strings.TrimSpace(os.Getenv("ANT_TEST_FINGERPRINT_CHROMIUM"))
	if clearBinary == "" || fpBinary == "" {
		t.Skip("set ANT_TEST_CLEARCOTE and ANT_TEST_FINGERPRINT_CHROMIUM to run v2.1 native dual-kernel tests")
	}
	const corpusDir = `D:\逆向\指纹浏览器`
	if _, err := os.Stat(corpusDir); err != nil {
		t.Skipf("local reverse corpus not found at %s", corpusDir)
	}

	srv := startControlledFiveContextServer(t)
	app, _ := setupTestAppWithSQLite(t)

	ccCore := config.BrowserCore{
		CoreId:             "native-cc-150",
		CoreName:           "Clearcote 150",
		CorePath:           filepath.Dir(clearBinary),
		FingerprintBackend: config.FingerprintBackendClearcote,
	}
	fpCore := config.BrowserCore{
		CoreId:             "native-fp-150",
		CoreName:           "fingerprint-chromium 150",
		CorePath:           filepath.Dir(fpBinary),
		FingerprintBackend: config.FingerprintBackendFingerprintChromium,
	}
	app.config.Browser.Cores = []config.BrowserCore{ccCore, fpCore}
	_ = app.browserMgr.CoreDAO.Upsert(ccCore)
	_ = app.browserMgr.CoreDAO.Upsert(fpCore)

	// Import a representative subset of real K1 Chrome, K1 Edge, M1, and M2 files from D:\逆向\指纹浏览器
	subsetDir := t.TempDir()
	realSamples := []string{
		filepath.Join(corpusDir, "persona_templates", "templates", "kameleo-derived-0923.json"),
		filepath.Join(corpusDir, "07_MoreLogin", "persona_templates", "templates", "MLT-0001.json"),
		filepath.Join(corpusDir, "07_MoreLogin", "persona_templates", "templates", "MLT-0105.json"),
	}
	// Also pick one real K1 Windows Edge template dynamically
	kEntries, _ := os.ReadDir(filepath.Join(corpusDir, "persona_templates", "templates"))
	for _, entry := range kEntries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		fp := filepath.Join(corpusDir, "persona_templates", "templates", entry.Name())
		b, err := os.ReadFile(fp)
		if err != nil {
			continue
		}
		if strings.Contains(string(b), `"family": "windows"`) && strings.Contains(string(b), `"brand": "Edge"`) {
			realSamples = append(realSamples, fp)
			break
		}
	}
	for _, src := range realSamples {
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatalf("read real sample %s: %v", src, err)
		}
		if err := os.WriteFile(filepath.Join(subsetDir, filepath.Base(src)), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	summary, err := app.BrowserFingerprintTemplateImportDir(subsetDir)
	if err != nil {
		t.Fatalf("ImportDir real samples failed: %v", err)
	}
	if summary.P0Imported != len(realSamples) {
		t.Fatalf("expected %d P0 real samples imported, got %+v", len(realSamples), summary)
	}

	// Setup cached US proxy geo for Proxy-Geo Sync validation
	proxyHealthBytes, _ := json.Marshal(ProxyIPHealthResult{
		ProxyId: "native-proxy-ny",
		Ok:      true,
		IP:      "198.51.100.88",
		Country: "US",
		City:    "New York",
		RawData: map[string]any{"timezone": "America/New_York", "lat": "40.7128", "lon": "-74.0060"},
	})
	_ = app.browserMgr.ProxyDAO.Upsert(config.BrowserProxy{ProxyId: "native-proxy-ny", ProxyName: "US NY", ProxyConfig: "http://127.0.0.1:19998"})
	_ = app.browserMgr.ProxyDAO.UpdateIPHealthResult("native-proxy-ny", string(proxyHealthBytes))

	// 1. Clearcote + real M2 (MLT-0105) in BALANCED preset + Proxy-Geo Sync + 5-Context ServiceWorker check
	t.Run("Clearcote_RealM2_Balanced_FiveContexts", func(t *testing.T) {
		prof := &BrowserProfile{ProfileId: "nat-cc-m2-bal", ProfileName: "CC M2 Bal", CoreId: ccCore.CoreId, ProxyId: "native-proxy-ny"}
		app.browserMgr.Profiles[prof.ProfileId] = prof
		_ = app.browserMgr.ProfileDAO.Upsert(prof)

		applied, err := app.BrowserProfileApplyFingerprintTemplate(ApplyFingerprintTemplateRequest{
			ProfileID:        prof.ProfileId,
			TemplateID:       "MLT-0105",
			Preset:           string(persona.PresetBalanced),
			ProxyGeoSync:     persona.ProxyGeoSync{Timezone: true, WebRTCIP: true, Geolocation: true},
			ForceTemplateGPU: true,
		})
		if err != nil {
			t.Fatalf("apply MLT-0105 failed: %v", err)
		}
		t.Logf("Clearcote MLT-0105 balanced encodedLen=%d warnings=%v", applied.EncodedLen, applied.Warnings)

		rep := app.buildBrowserFingerprintCapabilityReport(prof.ProfileId, prof.CoreId, prof.FingerprintArgs)
		ccArgs, err := prepareClearcoteProfileArgs(prof.FingerprintArgs, rep.LaunchArgs)
		if err != nil {
			t.Fatalf("prepareClearcoteProfileArgs failed: %v", err)
		}
		finalArgs, err := app.applyActivePersonaLaunchPolicy(prof, browserStartInput{ProfileID: prof.ProfileId}, "http://127.0.0.1:19998", ccArgs)
		if err != nil {
			t.Fatalf("applyActivePersonaLaunchPolicy failed: %v", err)
		}

		userData := filepath.Join(t.TempDir(), "ud-cc-m2-bal")
		rt, extra := launchRealKernelAndProbe(t, clearBinary, userData, finalArgs, srv.URL+"/")

		if rt.Webdriver {
			t.Fatal("navigator.webdriver must be false")
		}
		if rt.Platform != "Win32" {
			t.Fatalf("expected Win32 platform, got %q", rt.Platform)
		}
		if rt.Timezone != "America/New_York" {
			t.Fatalf("expected synced timezone America/New_York, got %q", rt.Timezone)
		}
		if rt.HardwareConcurrency != 32 {
			t.Fatalf("expected MLT-0105 CPU=32 from compiled Clearcote profile, got %d", rt.HardwareConcurrency)
		}
		if rt.DeviceMemory != 8 {
			t.Fatalf("expected MLT-0105 RAM=8, got %v", rt.DeviceMemory)
		}
		if rt.ScreenWidth == 1707 && rt.ScreenHeight == 960 {
			t.Fatalf("MoreLogin 1707x960 host screen leak appeared in live browser!")
		}
		if rt.AvailHeight >= rt.ScreenHeight || rt.AvailHeight <= 0 {
			t.Fatalf("expected valid availHeight < screenHeight from snake_case Clearcote screen, got %dx%d avail %dx%d", rt.ScreenWidth, rt.ScreenHeight, rt.AvailWidth, rt.AvailHeight)
		}
		if !strings.Contains(rt.WebGLRenderer, "GTX 750 Ti") {
			t.Fatalf("expected MLT-0105 WebGL renderer GTX 750 Ti from Clearcote profile, got %q / %q", rt.WebGLVendor, rt.WebGLRenderer)
		}
		if !strings.Contains(rt.UserAgent, "Chrome/150.") {
			t.Fatalf("expected kernel-aligned Chrome/150 UA (not drifted 152), got %q", rt.UserAgent)
		}
		if !rt.ServiceWorker.Executed {
			t.Fatalf("expected real ServiceWorker 5th context executed=true, got %+v", rt.ServiceWorker)
		}
		expected := app.fingerprintExpectedForProfile(prof.ProfileId, prof, finalArgs)
		status, issues := assessFingerprintRuntime(rt, expected)
		if status != "passed_basic" {
			t.Fatalf("5-context assessment failed: status=%s issues=%v (SW=%+v, Worker=%+v, SharedWorker=%+v, Iframe=%+v)",
				status, issues, rt.ServiceWorker, rt.Worker, rt.SharedWorker, rt.Iframe)
		}
		if hdrs, ok := extra["headers"].(map[string]any); ok {
			if hdrs["userAgent"] != rt.UserAgent {
				t.Fatalf("HTTP User-Agent %q != JS navigator.userAgent %q", hdrs["userAgent"], rt.UserAgent)
			}
		}
		if nativeCanvas, _ := extra["nativeCanvas"].(bool); !nativeCanvas {
			t.Fatal("HTMLCanvasElement.prototype.toDataURL did not report [native code]")
		}
		t.Logf("Clearcote MLT-0105 BALANCED PASS: UA=%s CPU=%d RAM=%g Screen=%dx%d@%g GPU=%s/%s TZ=%s SW_Executed=%v",
			rt.UserAgent, rt.HardwareConcurrency, rt.DeviceMemory, rt.ScreenWidth, rt.ScreenHeight, rt.DevicePixelRatio,
			rt.WebGLVendor, rt.WebGLRenderer, rt.Timezone, rt.ServiceWorker.Executed)
	})

	// 2. Clearcote + real K1 (kameleo-derived-0923, originally Chrome 155 + Apple fonts) in REGISTRATION_STEALTH preset
	t.Run("Clearcote_RealK1_RegistrationStealth_FiveContexts", func(t *testing.T) {
		prof := &BrowserProfile{ProfileId: "nat-cc-k1-reg", ProfileName: "CC K1 Reg", CoreId: ccCore.CoreId, ProxyId: "native-proxy-ny"}
		app.browserMgr.Profiles[prof.ProfileId] = prof
		_ = app.browserMgr.ProfileDAO.Upsert(prof)

		_, err := app.BrowserProfileApplyFingerprintTemplate(ApplyFingerprintTemplateRequest{
			ProfileID:    prof.ProfileId,
			TemplateID:   "kameleo-derived-0923",
			Preset:       string(persona.PresetRegistrationStealth),
			ProxyGeoSync: persona.ProxyGeoSync{Timezone: true, WebRTCIP: true},
		})
		if err != nil {
			t.Fatalf("apply kameleo-derived-0923 failed: %v", err)
		}
		rep := app.buildBrowserFingerprintCapabilityReport(prof.ProfileId, prof.CoreId, prof.FingerprintArgs)
		ccArgs, err := prepareClearcoteProfileArgs(prof.FingerprintArgs, rep.LaunchArgs)
		if err != nil {
			t.Fatalf("prepareClearcoteProfileArgs failed: %v", err)
		}
		finalArgs, err := app.applyActivePersonaLaunchPolicy(prof, browserStartInput{ProfileID: prof.ProfileId}, "http://127.0.0.1:19998", ccArgs)
		if err != nil {
			t.Fatalf("applyActivePersonaLaunchPolicy failed: %v", err)
		}

		userData := filepath.Join(t.TempDir(), "ud-cc-k1-reg")
		rt, extra := launchRealKernelAndProbe(t, clearBinary, userData, finalArgs, srv.URL+"/")

		if rt.Webdriver {
			t.Fatal("navigator.webdriver must be false")
		}
		if !strings.Contains(rt.UserAgent, "Chrome/150.") {
			t.Fatalf("K1 Chrome 155 must align to kernel Chrome 150, got %q", rt.UserAgent)
		}
		if rt.HardwareConcurrency != 16 || rt.DeviceMemory != 8 {
			t.Fatalf("expected K1 CPU=16 RAM=8 (clamped from 16), got CPU=%d RAM=%g", rt.HardwareConcurrency, rt.DeviceMemory)
		}
		if !rt.ServiceWorker.Executed {
			t.Fatalf("expected ServiceWorker executed=true, got %+v", rt.ServiceWorker)
		}
		expected := app.fingerprintExpectedForProfile(prof.ProfileId, prof, finalArgs)
		status, issues := assessFingerprintRuntime(rt, expected)
		if status != "passed_basic" {
			t.Fatalf("registration_stealth 5-context assessment failed: status=%s issues=%v", status, issues)
		}
		quota, _ := extra["quota"].(float64)
		t.Logf("Clearcote K1 REGISTRATION_STEALTH PASS: UA=%s CPU=%d RAM=%g Quota=%.0fMB TZ=%s SW_Executed=%v",
			rt.UserAgent, rt.HardwareConcurrency, rt.DeviceMemory, quota/(1024*1024), rt.Timezone, rt.ServiceWorker.Executed)
	})

	// 3. fingerprint-chromium 150 + real K1 template + Proxy-Geo Sync + 5-Context ServiceWorker check
	t.Run("FPChromium_RealK1_FiveContexts", func(t *testing.T) {
		prof := &BrowserProfile{ProfileId: "nat-fp-k1", ProfileName: "FP K1", CoreId: fpCore.CoreId, ProxyId: "native-proxy-ny"}
		app.browserMgr.Profiles[prof.ProfileId] = prof
		_ = app.browserMgr.ProfileDAO.Upsert(prof)

		applied, err := app.BrowserProfileApplyFingerprintTemplate(ApplyFingerprintTemplateRequest{
			ProfileID:    prof.ProfileId,
			TemplateID:   "kameleo-derived-0923",
			Preset:       string(persona.PresetBalanced),
			ProxyGeoSync: persona.ProxyGeoSync{Timezone: true},
		})
		if err != nil {
			t.Fatalf("apply kameleo-derived-0923 on fp-chromium failed: %v", err)
		}
		if len(applied.DegradedFields) < 6 {
			t.Fatalf("expected degraded fields listed for fp-chromium, got %v", applied.DegradedFields)
		}
		rep := app.buildBrowserFingerprintCapabilityReport(prof.ProfileId, prof.CoreId, prof.FingerprintArgs)
		finalArgs, err := app.applyActivePersonaLaunchPolicy(prof, browserStartInput{ProfileID: prof.ProfileId}, "http://127.0.0.1:19998", rep.LaunchArgs)
		if err != nil {
			t.Fatalf("applyActivePersonaLaunchPolicy failed: %v", err)
		}

		userData := filepath.Join(t.TempDir(), "ud-fp-k1")
		t.Logf("FPChromium finalArgs=%v", finalArgs)
		rt, _ := launchRealKernelAndProbe(t, fpBinary, userData, finalArgs, srv.URL+"/")

		if rt.Webdriver {
			t.Fatal("navigator.webdriver must be false")
		}
		if rt.HardwareConcurrency != 16 {
			t.Fatalf("expected fp-chromium CPU=16, got %d", rt.HardwareConcurrency)
		}
		if rt.Timezone != "America/New_York" {
			t.Fatalf("expected synced timezone America/New_York, got %q", rt.Timezone)
		}
		if !strings.Contains(rt.UserAgent, "Chrome/150.") {
			t.Fatalf("expected kernel-aligned Chrome/150 UA, got %q", rt.UserAgent)
		}
		if !rt.ServiceWorker.Executed {
			t.Fatalf("expected ServiceWorker executed=true on fp-chromium, got %+v", rt.ServiceWorker)
		}
		expected := app.fingerprintExpectedForProfile(prof.ProfileId, prof, finalArgs)
		status, issues := assessFingerprintRuntime(rt, expected)
		if status != "passed_basic" {
			t.Fatalf("fp-chromium 5-context assessment failed: status=%s issues=%v", status, issues)
		}
		t.Logf("fingerprint-chromium K1 PASS: UA=%s CPU=%d TZ=%s SW_Executed=%v Degraded=%d",
			rt.UserAgent, rt.HardwareConcurrency, rt.Timezone, rt.ServiceWorker.Executed, len(applied.DegradedFields))
	})
}

// TestV21NativeAcceptanceMatrixAndLegacyUpgradeZeroDrift fulfills Section 5 & P0 Legacy Zero-Drift
// of ANTBROWSER_FINGERPRINT_ACCEPTANCE_V2.md using real Clearcote 150 and fingerprint-chromium 150
// binaries against real converted templates from D:\逆向\指纹浏览器 (10 Clearcote + 5 FPChromium +
// restart stability + cross-profile differentiation + live pre/post legacy upgrade zero-drift).
func TestV21NativeAcceptanceMatrixAndLegacyUpgradeZeroDrift(t *testing.T) {
	clearBinary := strings.TrimSpace(os.Getenv("ANT_TEST_CLEARCOTE"))
	fpBinary := strings.TrimSpace(os.Getenv("ANT_TEST_FINGERPRINT_CHROMIUM"))
	if clearBinary == "" || fpBinary == "" {
		t.Skip("set ANT_TEST_CLEARCOTE and ANT_TEST_FINGERPRINT_CHROMIUM to run full v2.1 native acceptance matrix")
	}
	const corpusDir = `D:\逆向\指纹浏览器`
	if _, err := os.Stat(corpusDir); err != nil {
		t.Skipf("local reverse corpus not found at %s", corpusDir)
	}

	srv := startControlledFiveContextServer(t)
	app, _ := setupTestAppWithSQLite(t)

	ccCore := config.BrowserCore{
		CoreId:             "mat-cc-150",
		CoreName:           "Clearcote 150",
		CorePath:           filepath.Dir(clearBinary),
		FingerprintBackend: config.FingerprintBackendClearcote,
	}
	fpCore := config.BrowserCore{
		CoreId:             "mat-fp-150",
		CoreName:           "fingerprint-chromium 150",
		CorePath:           filepath.Dir(fpBinary),
		FingerprintBackend: config.FingerprintBackendFingerprintChromium,
	}
	app.config.Browser.Cores = []config.BrowserCore{ccCore, fpCore}
	_ = app.browserMgr.CoreDAO.Upsert(ccCore)
	_ = app.browserMgr.CoreDAO.Upsert(fpCore)

	// Setup US proxy geo for live Proxy-Geo Sync
	proxyHealthBytes, _ := json.Marshal(ProxyIPHealthResult{
		ProxyId: "mat-proxy-us",
		Ok:      true,
		IP:      "203.0.113.42",
		Country: "US",
		City:    "Los Angeles",
		RawData: map[string]any{"timezone": "America/Los_Angeles", "lat": "34.0522", "lon": "-118.2437"},
	})
	_ = app.browserMgr.ProxyDAO.Upsert(config.BrowserProxy{ProxyId: "mat-proxy-us", ProxyName: "US LA", ProxyConfig: "http://127.0.0.1:19997"})
	_ = app.browserMgr.ProxyDAO.UpdateIPHealthResult("mat-proxy-us", string(proxyHealthBytes))

	// Import the full local corpus (all 1,162 files -> 377 P0) directly into isolated temp SQLite!
	summary, err := app.BrowserFingerprintTemplateImportDir(corpusDir)
	if err != nil {
		t.Fatalf("full corpus ImportDir failed: %v", err)
	}
	if summary.P0Imported < 350 {
		t.Fatalf("expected >= 350 P0 templates from full corpus, got %+v", summary)
	}
	t.Logf("Full corpus imported into temp SQLite: scanned=%d p0=%d p1=%d excluded=%d",
		summary.TotalScanned, summary.P0Imported, summary.P1Imported, summary.ExcludedCount)

	// Pick 10 diverse real P0 templates covering K1 Chrome, K1 Edge, M1, and M2
	pickByFilter := func(format string, brand string, limit int) []string {
		res, err := app.BrowserFingerprintTemplateList(browser.FingerprintTemplateFilter{
			Pool:        string(persona.PoolP0WindowsChromium),
			Deduplicate: true,
			Limit:       500,
			Offset:      0,
		})
		if err != nil {
			t.Fatalf("list templates (%s/%s): %v", format, brand, err)
		}
		out := make([]string, 0, limit)
		for _, item := range res.Items {
			if format != "" && !strings.EqualFold(item.Format, format) {
				continue
			}
			if brand != "" && !strings.EqualFold(item.BrowserBrand, brand) {
				continue
			}
			out = append(out, item.TemplateID)
			if len(out) >= limit {
				break
			}
		}
		if len(out) < limit {
			t.Fatalf("expected at least %d templates for format=%s brand=%s, got %d", limit, format, brand, len(out))
		}
		return out
	}

	ccTemplates := []struct {
		id     string
		preset persona.StealthPreset
	}{}
	k1Chrome := pickByFilter(string(persona.FormatK1), "Chrome", 4)
	k1Edge := pickByFilter(string(persona.FormatK1), "Edge", 2)
	m1Ids := pickByFilter(string(persona.FormatM1), "", 2)
	m2Ids := pickByFilter(string(persona.FormatM2), "", 2)

	presets := []persona.StealthPreset{persona.PresetRegistrationStealth, persona.PresetBalanced, persona.PresetHighIsolation}
	allTen := append(append(append([]string{}, k1Chrome...), k1Edge...), append(m1Ids, m2Ids...)...)
	for i, tid := range allTen {
		ccTemplates = append(ccTemplates, struct {
			id     string
			preset persona.StealthPreset
		}{id: tid, preset: presets[i%len(presets)]})
	}

	// 1. Clearcote 150: 10 real converted templates across K1 Chrome, K1 Edge, M1, M2 & all 3 presets
	t.Run("Clearcote_10RealTemplates_AllPresets", func(t *testing.T) {
		var savedRuntimes []BrowserFingerprintRuntimeInfo
		for i, tc := range ccTemplates {
			profID := fmt.Sprintf("mat-cc-%02d", i)
			prof := &BrowserProfile{ProfileId: profID, ProfileName: profID, CoreId: ccCore.CoreId, ProxyId: "mat-proxy-us"}
			app.browserMgr.Profiles[profID] = prof
			_ = app.browserMgr.ProfileDAO.Upsert(prof)

			applied, err := app.BrowserProfileApplyFingerprintTemplate(ApplyFingerprintTemplateRequest{
				ProfileID:        profID,
				TemplateID:       tc.id,
				Preset:           string(tc.preset),
				ProxyGeoSync:     persona.ProxyGeoSync{Timezone: true, WebRTCIP: true, Geolocation: true},
				ForceTemplateGPU: tc.preset != persona.PresetRegistrationStealth,
			})
			if err != nil {
				t.Fatalf("[%d:%s/%s] apply failed: %v", i, tc.id, tc.preset, err)
			}
			if applied.EncodedLen <= 0 || applied.EncodedLen > 24000 {
				t.Fatalf("[%d:%s] invalid Clearcote encodedLen=%d", i, tc.id, applied.EncodedLen)
			}

			rep := app.buildBrowserFingerprintCapabilityReport(profID, prof.CoreId, prof.FingerprintArgs)
			ccArgs, err := prepareClearcoteProfileArgs(prof.FingerprintArgs, rep.LaunchArgs)
			if err != nil {
				t.Fatalf("[%d:%s] prepareClearcoteProfileArgs: %v", i, tc.id, err)
			}
			finalArgs, err := app.applyActivePersonaLaunchPolicy(prof, browserStartInput{ProfileID: profID}, "http://127.0.0.1:19997", ccArgs)
			if err != nil {
				t.Fatalf("[%d:%s] applyActivePersonaLaunchPolicy: %v", i, tc.id, err)
			}

			rt, extra := launchRealKernelAndProbe(t, clearBinary, filepath.Join(t.TempDir(), profID), finalArgs, srv.URL+"/")
			if rt.Webdriver {
				t.Fatalf("[%d:%s] webdriver=true", i, tc.id)
			}
			if rt.Platform != "Win32" {
				t.Fatalf("[%d:%s] platform=%q want Win32", i, tc.id, rt.Platform)
			}
			if !strings.Contains(rt.UserAgent, "Chrome/150.") {
				t.Fatalf("[%d:%s] UA version drift: %q", i, tc.id, rt.UserAgent)
			}
			if rt.Timezone != "America/Los_Angeles" {
				t.Fatalf("[%d:%s] TZ=%q want America/Los_Angeles", i, tc.id, rt.Timezone)
			}
			if rt.ScreenWidth == 1707 && rt.ScreenHeight == 960 {
				t.Fatalf("[%d:%s] MoreLogin 1707x960 host screen leak!", i, tc.id)
			}
			if strings.Contains(strings.ToLower(rt.WebGLRenderer), "swiftshader") {
				t.Fatalf("[%d:%s] software SwiftShader GPU leaked into P0 pool: %q", i, tc.id, rt.WebGLRenderer)
			}
			if !rt.ServiceWorker.Executed {
				t.Fatalf("[%d:%s] ServiceWorker did not execute: %+v", i, tc.id, rt.ServiceWorker)
			}
			expected := app.fingerprintExpectedForProfile(profID, prof, finalArgs)
			if status, issues := assessFingerprintRuntime(rt, expected); status != "passed_basic" {
				t.Fatalf("[%d:%s/%s] 5-context failed: status=%s issues=%v", i, tc.id, tc.preset, status, issues)
			}
			if hdrs, ok := extra["headers"].(map[string]any); ok && hdrs["userAgent"] != rt.UserAgent {
				t.Fatalf("[%d:%s] HTTP UA != JS UA", i, tc.id)
			}
			if nativeCanvas, _ := extra["nativeCanvas"].(bool); !nativeCanvas {
				t.Fatalf("[%d:%s] toDataURL is not [native code]", i, tc.id)
			}
			savedRuntimes = append(savedRuntimes, rt)
			t.Logf("  [CC %02d/10] PASS id=%s preset=%s CPU=%d RAM=%g Screen=%dx%d@%g GPU=%s Canvas=%s SW=ok",
				i+1, tc.id, tc.preset, rt.HardwareConcurrency, rt.DeviceMemory, rt.ScreenWidth, rt.ScreenHeight, rt.DevicePixelRatio,
				rt.WebGLRenderer, rt.CanvasHash)
		}

		// Cross-profile differentiation check across the 10 distinct templates (balanced/high_isolation have noise -> distinct hashes)
		uniqueCanvas := map[string]bool{}
		uniqueGPU := map[string]bool{}
		for _, rt := range savedRuntimes {
			if rt.CanvasHash != "" {
				uniqueCanvas[rt.CanvasHash] = true
			}
			if rt.WebGLRenderer != "" {
				uniqueGPU[rt.WebGLRenderer] = true
			}
		}
		if len(uniqueCanvas) < 4 {
			t.Fatalf("expected diverse canvas hashes across 10 profiles, got only %d unique (%v)", len(uniqueCanvas), uniqueCanvas)
		}
		if len(uniqueGPU) < 3 {
			t.Fatalf("expected diverse GPU renderers across 10 profiles, got only %d unique (%v)", len(uniqueGPU), uniqueGPU)
		}
		t.Logf("Clearcote 10-template diversity PASS: uniqueCanvas=%d uniqueGPU=%d", len(uniqueCanvas), len(uniqueGPU))
	})

	// 2. Restart stability: close and relaunch the same Clearcote balanced profile -> 100% identical hashes
	t.Run("Clearcote_RestartStability", func(t *testing.T) {
		profID := "mat-cc-restart"
		prof := &BrowserProfile{ProfileId: profID, ProfileName: profID, CoreId: ccCore.CoreId, ProxyId: "mat-proxy-us"}
		app.browserMgr.Profiles[profID] = prof
		_ = app.browserMgr.ProfileDAO.Upsert(prof)
		if _, err := app.BrowserProfileApplyFingerprintTemplate(ApplyFingerprintTemplateRequest{
			ProfileID:        profID,
			TemplateID:       m2Ids[0],
			Preset:           string(persona.PresetBalanced),
			ProxyGeoSync:     persona.ProxyGeoSync{Timezone: true, WebRTCIP: true},
			ForceTemplateGPU: true,
		}); err != nil {
			t.Fatalf("apply restart template failed: %v", err)
		}
		rep := app.buildBrowserFingerprintCapabilityReport(profID, prof.CoreId, prof.FingerprintArgs)
		ccArgs, err := prepareClearcoteProfileArgs(prof.FingerprintArgs, rep.LaunchArgs)
		if err != nil {
			t.Fatal(err)
		}
		finalArgs, err := app.applyActivePersonaLaunchPolicy(prof, browserStartInput{ProfileID: profID}, "http://127.0.0.1:19997", ccArgs)
		if err != nil {
			t.Fatal(err)
		}
		ud := filepath.Join(t.TempDir(), "ud-restart")
		rt1, _ := launchRealKernelAndProbe(t, clearBinary, ud, finalArgs, srv.URL+"/")
		rt2, _ := launchRealKernelAndProbe(t, clearBinary, ud, finalArgs, srv.URL+"/")
		if rt1.CanvasHash != rt2.CanvasHash || rt1.AudioHash != rt2.AudioHash || rt1.WebGLRenderer != rt2.WebGLRenderer || rt1.HardwareConcurrency != rt2.HardwareConcurrency || rt1.ScreenWidth != rt2.ScreenWidth {
			t.Fatalf("restart stability drift!\nrun1=%+v\nrun2=%+v", rt1, rt2)
		}
		t.Logf("Clearcote Restart Stability PASS: canvas=%s audio=%s gpu=%s cpu=%d screen=%dx%d",
			rt1.CanvasHash, rt1.AudioHash, rt1.WebGLRenderer, rt1.HardwareConcurrency, rt1.ScreenWidth, rt1.ScreenHeight)
	})

	// 3. fingerprint-chromium 150: 5 real converted templates covering K1 Chrome, K1 Edge, M1, M2
	t.Run("FPChromium_5RealTemplates", func(t *testing.T) {
		fpFive := []string{k1Chrome[0], k1Chrome[1], k1Edge[0], m1Ids[0], m2Ids[0]}
		uniqueCanvas := map[string]bool{}
		for i, tid := range fpFive {
			profID := fmt.Sprintf("mat-fp-%02d", i)
			prof := &BrowserProfile{ProfileId: profID, ProfileName: profID, CoreId: fpCore.CoreId, ProxyId: "mat-proxy-us"}
			app.browserMgr.Profiles[profID] = prof
			_ = app.browserMgr.ProfileDAO.Upsert(prof)

			applied, err := app.BrowserProfileApplyFingerprintTemplate(ApplyFingerprintTemplateRequest{
				ProfileID:    profID,
				TemplateID:   tid,
				Preset:       string(persona.PresetBalanced),
				ProxyGeoSync: persona.ProxyGeoSync{Timezone: true},
			})
			if err != nil {
				t.Fatalf("[FP %d:%s] apply failed: %v", i, tid, err)
			}
			if len(applied.DegradedFields) < 6 {
				t.Fatalf("[FP %d:%s] expected transparent degraded fields, got %v", i, tid, applied.DegradedFields)
			}
			rep := app.buildBrowserFingerprintCapabilityReport(profID, prof.CoreId, prof.FingerprintArgs)
			finalArgs, err := app.applyActivePersonaLaunchPolicy(prof, browserStartInput{ProfileID: profID}, "http://127.0.0.1:19997", rep.LaunchArgs)
			if err != nil {
				t.Fatalf("[FP %d:%s] policy failed: %v", i, tid, err)
			}
			// Verify --disable-sync sanitizer strips it for bound fp-chromium profiles
			cleanedExtra := app.sanitizePersonaExtraLaunchArgs(prof, []string{"--disable-sync", "--no-first-run"})
			for _, a := range cleanedExtra {
				if strings.EqualFold(a, "--disable-sync") {
					t.Fatalf("[FP %d:%s] expected --disable-sync stripped for bound fp-chromium profile", i, tid)
				}
			}

			rt, _ := launchRealKernelAndProbe(t, fpBinary, filepath.Join(t.TempDir(), profID), finalArgs, srv.URL+"/")
			if rt.Webdriver {
				t.Fatalf("[FP %d:%s] webdriver=true", i, tid)
			}
			if !strings.Contains(rt.UserAgent, "Chrome/150.") {
				t.Fatalf("[FP %d:%s] UA drift: %q", i, tid, rt.UserAgent)
			}
			if rt.Timezone != "America/Los_Angeles" {
				t.Fatalf("[FP %d:%s] TZ=%q want America/Los_Angeles", i, tid, rt.Timezone)
			}
			if !rt.ServiceWorker.Executed {
				t.Fatalf("[FP %d:%s] ServiceWorker failed: %+v", i, tid, rt.ServiceWorker)
			}
			expected := app.fingerprintExpectedForProfile(profID, prof, finalArgs)
			if status, issues := assessFingerprintRuntime(rt, expected); status != "passed_basic" {
				t.Fatalf("[FP %d:%s] 5-context failed: status=%s issues=%v", i, tid, status, issues)
			}
			if rt.CanvasHash != "" {
				uniqueCanvas[rt.CanvasHash] = true
			}
			t.Logf("  [FP %02d/05] PASS id=%s CPU=%d TZ=%s Canvas=%s SW=ok Degraded=%d",
				i+1, tid, rt.HardwareConcurrency, rt.Timezone, rt.CanvasHash, len(applied.DegradedFields))
		}
		if len(uniqueCanvas) < 4 {
			t.Fatalf("expected distinct canvas hashes across 5 fp-chromium profiles, got %d (%v)", len(uniqueCanvas), uniqueCanvas)
		}
	})

	// 4. Live P0 Legacy Freeze Zero-Drift: an unmodified pre-v2.1 profile (no binding row)
	// MUST produce identical launchArgs and identical live runtime fingerprint hashes even after
	// v2.1 template library import and Migration 23.
	t.Run("Live_LegacyProfile_ZeroDrift_DualKernel", func(t *testing.T) {
		legacyCC := &BrowserProfile{
			ProfileId:   "legacy-live-cc-v200",
			ProfileName: "Warmed v2.0.0 Clearcote Profile",
			CoreId:      ccCore.CoreId,
			ProxyId:     "mat-proxy-us",
			FingerprintArgs: []string{
				"--fingerprint=88776655",
				"--fingerprint-brand=Chrome",
				"--fingerprint-platform=windows",
				"--fingerprint-hardware-concurrency=8",
				"--lang=en-US",
				"--accept-lang=en-US,en",
				"--timezone=Asia/Tokyo",
			},
		}
		app.browserMgr.Profiles[legacyCC.ProfileId] = legacyCC
		_ = app.browserMgr.ProfileDAO.Upsert(legacyCC)

		repBefore := app.buildBrowserFingerprintCapabilityReport(legacyCC.ProfileId, legacyCC.CoreId, legacyCC.FingerprintArgs)
		ccBefore, err := prepareClearcoteProfileArgs(legacyCC.FingerprintArgs, repBefore.LaunchArgs)
		if err != nil {
			t.Fatal(err)
		}
		// Ensure applyActivePersonaLaunchPolicy does NOT overwrite Asia/Tokyo with US proxy timezone or inject v2.1 flags!
		ccAfter, err := app.applyActivePersonaLaunchPolicy(legacyCC, browserStartInput{ProfileID: legacyCC.ProfileId}, "http://127.0.0.1:19997", ccBefore)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(ccBefore, "\x00") != strings.Join(ccAfter, "\x00") {
			t.Fatalf("Legacy Clearcote launchArgs drifted!\nbefore=%v\nafter=%v", ccBefore, ccAfter)
		}
		// Ensure sanitizePersonaExtraLaunchArgs also leaves legacy LaunchArgs byte-for-byte identical
		legacyExtra := []string{"--disable-sync", "--no-first-run"}
		if strings.Join(app.sanitizePersonaExtraLaunchArgs(legacyCC, legacyExtra), "\x00") != strings.Join(legacyExtra, "\x00") {
			t.Fatal("Legacy profile extra launch args were mutated!")
		}

		udCC := filepath.Join(t.TempDir(), "ud-legacy-cc")
		rtBefore, _ := launchRealKernelAndProbe(t, clearBinary, udCC, ccBefore, srv.URL+"/")
		rtAfter, _ := launchRealKernelAndProbe(t, clearBinary, udCC, ccAfter, srv.URL+"/")
		if rtBefore.Timezone != "Asia/Tokyo" || rtAfter.Timezone != "Asia/Tokyo" {
			t.Fatalf("Legacy timezone drifted away from Asia/Tokyo: before=%q after=%q", rtBefore.Timezone, rtAfter.Timezone)
		}
		if rtBefore.CanvasHash != rtAfter.CanvasHash || rtBefore.AudioHash != rtAfter.AudioHash || rtBefore.WebGLRenderer != rtAfter.WebGLRenderer || rtBefore.UserAgent != rtAfter.UserAgent {
			t.Fatalf("Legacy Clearcote live runtime fingerprint drifted!\nbefore=%+v\nafter=%+v", rtBefore, rtAfter)
		}
		t.Logf("Live Legacy Zero-Drift Clearcote PASS: TZ=%s CPU=%d Canvas=%s Audio=%s (0 drift)",
			rtAfter.Timezone, rtAfter.HardwareConcurrency, rtAfter.CanvasHash, rtAfter.AudioHash)
	})
}
