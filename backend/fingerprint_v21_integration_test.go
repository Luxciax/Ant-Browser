package backend

import (
	"ant-chrome/backend/internal/browser"
	"ant-chrome/backend/internal/config"
	"ant-chrome/backend/internal/database"
	"ant-chrome/backend/internal/persona"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func setupTestAppWithSQLite(t *testing.T) (*App, *database.DB) {
	t.Helper()
	root := t.TempDir()
	db, err := database.NewDB(filepath.Join(root, "app.db"))
	if err != nil {
		t.Fatalf("NewDB failed: %v", err)
	}
	if err := db.Migrate(); err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	app := NewApp(root)
	app.config = config.DefaultConfig()
	app.browserMgr = browser.NewManager(app.config, root)
	app.db = db
	conn := db.GetConn()
	app.browserMgr.ProfileDAO = browser.NewSQLiteProfileDAO(conn)
	app.browserMgr.ProxyDAO = browser.NewSQLiteProxyDAO(conn)
	app.browserMgr.CoreDAO = browser.NewSQLiteCoreDAO(conn)
	app.browserMgr.EnvironmentDAO = browser.NewSQLiteEnvironmentIdentityDAO(conn)
	app.browserMgr.NetworkPolicyDAO = browser.NewSQLiteNetworkPolicyDAO(conn)
	app.browserMgr.TemplateBindingDAO = browser.NewSQLiteEnvironmentTemplateBindingDAO(conn)
	app.browserMgr.FingerprintTemplateDAO = browser.NewSQLiteFingerprintTemplateDAO(conn)
	app.browserMgr.PersonaBindingDAO = browser.NewSQLiteProfilePersonaBindingDAO(conn)
	app.browserMgr.InitData()
	return app, db
}

// TestLegacyEnvironmentByteForByteZeroDrift enforces the P0 Legacy Freeze invariant:
// Any profile created prior to v2.1 (v1.9.8 / v1.9.9 / v2.0.0) without an explicit persona binding
// MUST produce 100% byte-for-byte identical launchArgs before and after Migration 23 and v2.1 policy hook.
func TestLegacyEnvironmentByteForByteZeroDrift(t *testing.T) {
	app, _ := setupTestAppWithSQLite(t)

	// Register a Clearcote core and a fingerprint-chromium core
	clearcoteCore := config.BrowserCore{
		CoreId:             "core-clearcote-legacy",
		CoreName:           "Clearcote 150",
		CorePath:           filepath.Join(t.TempDir(), "clearcote"),
		FingerprintBackend: config.FingerprintBackendClearcote,
	}
	fpCore := config.BrowserCore{
		CoreId:             "core-fp-legacy",
		CoreName:           "FP Chromium 150",
		CorePath:           filepath.Join(t.TempDir(), "fp"),
		FingerprintBackend: config.FingerprintBackendFingerprintChromium,
	}
	app.config.Browser.Cores = []config.BrowserCore{clearcoteCore, fpCore}
	_ = app.browserMgr.CoreDAO.Upsert(clearcoteCore)
	_ = app.browserMgr.CoreDAO.Upsert(fpCore)

	// Legacy Clearcote profile (pre-v2.1: existing raw profile JSON + existing seed + existing args)
	legacyProfileJSON := filepath.Join(t.TempDir(), "legacy-raw.json")
	legacyRawBytes := []byte(`{"hardware_concurrency":4,"device_memory":4,"screen":{"width":1920,"height":1080},"custom_unmodified":true}`)
	if err := os.WriteFile(legacyProfileJSON, legacyRawBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	clearcoteLegacyArgs := []string{
		`--ant-clearcote-config={"mode":"profile","fingerprintProfile":{"source":"file","filePath":"` + strings.ReplaceAll(legacyProfileJSON, `\`, `\\`) + `"}}`,
		"--fingerprint=987654",
		"--fingerprint-platform=windows",
		"--fingerprint-brand=Chrome",
		"--lang=en-US",
		"--timezone=America/New_York",
	}
	legacyCC := &BrowserProfile{
		ProfileId:       "legacy-cc-001",
		ProfileName:     "Old Warm Account CC",
		CoreId:          clearcoteCore.CoreId,
		FingerprintArgs: append([]string{}, clearcoteLegacyArgs...),
	}
	legacyFP := &BrowserProfile{
		ProfileId:   "legacy-fp-001",
		ProfileName: "Old Warm Account FP",
		CoreId:      fpCore.CoreId,
		FingerprintArgs: []string{
			"--fingerprint=123456",
			"--fingerprint-platform=windows",
			"--fingerprint-brand=Chrome",
			"--fingerprint-hardware-concurrency=8",
			"--lang=en-US",
			"--timezone=Asia/Tokyo",
		},
	}
	app.browserMgr.Profiles[legacyCC.ProfileId] = legacyCC
	app.browserMgr.Profiles[legacyFP.ProfileId] = legacyFP

	// 1. Verify legacy profiles report IsLegacy=true & preset=legacy_passthrough
	for _, pid := range []string{legacyCC.ProfileId, legacyFP.ProfileId} {
		view, err := app.BrowserProfileGetPersonaBinding(pid)
		if err != nil {
			t.Fatalf("GetPersonaBinding(%s) failed: %v", pid, err)
		}
		if !view.IsLegacy || view.Preset != string(persona.PresetLegacyPassthrough) {
			t.Fatalf("expected legacy_passthrough for %s, got %+v", pid, view)
		}
	}

	// 2. Verify Clearcote legacy launchPlan + prepareClearcoteProfileArgs + applyActivePersonaLaunchPolicy
	// produces ZERO new v2.1 flags (--disable-fingerprint-noise, --storage-quota, --disable-quic, --webrtc-ip, etc.)
	ccReport := app.buildBrowserFingerprintCapabilityReport(legacyCC.ProfileId, legacyCC.CoreId, legacyCC.FingerprintArgs)
	ccArgs, err := prepareClearcoteProfileArgs(legacyCC.FingerprintArgs, ccReport.LaunchArgs)
	if err != nil {
		t.Fatalf("prepareClearcoteProfileArgs failed: %v", err)
	}
	afterCC, err := app.applyActivePersonaLaunchPolicy(legacyCC, browserStartInput{ProfileID: legacyCC.ProfileId}, "http://127.0.0.1:18080", ccArgs)
	if err != nil {
		t.Fatalf("applyActivePersonaLaunchPolicy blocked legacy profile: %v", err)
	}
	if !reflect.DeepEqual(ccArgs, afterCC) {
		t.Fatalf("legacy Clearcote args drifted!\nbefore: %v\nafter:  %v", ccArgs, afterCC)
	}
	joinedCC := strings.Join(afterCC, " ")
	for _, forbidden := range []string{
		"--disable-fingerprint-noise",
		"--disable-canvas-noise",
		"--disable-gpu-fingerprint",
		"--storage-quota=",
		"--fingerprint-tls-profile=",
		"--disable-quic",
		"--webrtc-ip=",
	} {
		if strings.Contains(joinedCC, forbidden) {
			t.Fatalf("legacy Clearcote profile silently received new flag %q: %v", forbidden, afterCC)
		}
	}

	// Verify legacy raw profile file bytes were NOT modified or re-sanitized
	diskBytes, err := os.ReadFile(legacyProfileJSON)
	if err != nil || string(diskBytes) != string(legacyRawBytes) {
		t.Fatalf("legacy raw profile bytes altered on disk!")
	}

	// 3. Verify fingerprint-chromium legacy profile has byte-for-byte zero drift
	fpReport := app.buildBrowserFingerprintCapabilityReport(legacyFP.ProfileId, legacyFP.CoreId, legacyFP.FingerprintArgs)
	afterFP, err := app.applyActivePersonaLaunchPolicy(legacyFP, browserStartInput{ProfileID: legacyFP.ProfileId}, "http://127.0.0.1:18080", fpReport.LaunchArgs)
	if err != nil {
		t.Fatalf("applyActivePersonaLaunchPolicy blocked legacy FP profile: %v", err)
	}
	if !reflect.DeepEqual(fpReport.LaunchArgs, afterFP) {
		t.Fatalf("legacy FP args drifted!\nbefore: %v\nafter:  %v", fpReport.LaunchArgs, afterFP)
	}
}

func TestV21TemplateImportApplyPresetAndProxyGeoSync(t *testing.T) {
	app, _ := setupTestAppWithSQLite(t)

	clearcoteCore := config.BrowserCore{
		CoreId:             "core-cc",
		CoreName:           "Clearcote 150",
		CorePath:           filepath.Join(t.TempDir(), "clearcote"),
		FingerprintBackend: config.FingerprintBackendClearcote,
	}
	fpCore := config.BrowserCore{
		CoreId:             "core-fp",
		CoreName:           "FP 150",
		CorePath:           filepath.Join(t.TempDir(), "fp"),
		FingerprintBackend: config.FingerprintBackendFingerprintChromium,
	}
	app.config.Browser.Cores = []config.BrowserCore{clearcoteCore, fpCore}
	_ = app.browserMgr.CoreDAO.Upsert(clearcoteCore)
	_ = app.browserMgr.CoreDAO.Upsert(fpCore)

	// Create a synthetic directory with 1 K1 Windows Chrome (with Apple font + Chrome 155),
	// 1 M2 Windows Chromium (with 1707x960@1.5 leak + full WebGL), and 1 Firefox (excluded)
	tplDir := t.TempDir()
	files := map[string]string{
		"k1-win.json": `{"schema_version":1,"template_id":"k1-win-01","source":{"product":"kameleo","hc_source":"estimated"},"os":{"family":"windows","version":"11.0","platform":"Win32"},"identity":{"brand":"Chrome","user_agent":"Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/155.0.0.0 Safari/537.36","ua_ch":{"platform":"Windows","platformVersion":"11.0.0","architecture":"x86","bitness":"64"}},"hardware":{"concurrency":8,"device_memory_gb":16},"screen":{"width":1920,"height":1080,"availWidth":1920,"availHeight":1040,"colorDepth":24,"scaleFactor":1},"i18n":{"language":"en-US","languages":["en-US","en"]},"fonts":{"mode":"fingerprint_list","list":["Arial","Apple Braille Outline 6 Dot","Segoe UI"]},"gpu":{"vendor":"Google Inc. (NVIDIA)","renderer":"ANGLE (NVIDIA, RTX 3070)"},"webrtc":{"mode":"disable_non_proxied_udp"},"seed":4192404240,"browser":{"product":"chrome","major":155,"version":"155.0.8059.40"}}`,
		"m2-win.json": `{"schema_version":1,"template_id":"MLT-0099","sample_id":"ML-0099","source":"morelogin","day":"2026-10-31","confidence":"preliminary","created_env":true,"fixed":{"os_family":"windows","browser_family":"chromium","platform":"Win32","userAgent":"Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/152.0.0.0 Safari/537.36","ua_ch":{"platform":"Windows","platformVersion":"10.0.0","architecture":"x86","bitness":"64"},"language":"en-US","languages":["en-US","en"],"timezone":"America/Los_Angeles","hardwareConcurrency":16,"deviceMemory":8,"screen":{"width":1707,"height":960,"availWidth":1707,"availHeight":912,"colorDepth":24,"pixelDepth":24,"devicePixelRatio":1.5},"gpu":{"webgl1":{"available":true,"unmaskedVendor":"Google Inc. (NVIDIA)","unmaskedRenderer":"ANGLE (NVIDIA, GTX 750 Ti)","maxTextureSize":16384,"extensions":["EXT_blend_minmax"]},"webgl2":{"available":true,"webgl2":true,"unmaskedVendor":"Google Inc. (NVIDIA)","unmaskedRenderer":"ANGLE (NVIDIA, GTX 750 Ti)","maxTextureSize":16384,"extensions":["EXT_clip_control"]},"raw_provider":"Google Inc. (NVIDIA)","raw_render":"ANGLE (NVIDIA, GTX 750 Ti)"}}}`,
		"k1-ff.json":  `{"schema_version":1,"template_id":"k1-ff-01","source":{"product":"kameleo"},"os":{"family":"windows","version":"10.0"},"identity":{"brand":"Firefox"},"browser":{"product":"firefox","major":130},"hardware":{"concurrency":8,"device_memory_gb":8},"screen":{"width":1920,"height":1080,"scaleFactor":1}}`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(tplDir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	summary, err := app.BrowserFingerprintTemplateImportDir(tplDir)
	if err != nil {
		t.Fatalf("ImportDir failed: %v", err)
	}
	if summary.TotalScanned != 3 || summary.P0Imported != 2 || summary.ExcludedCount != 1 || summary.AppleFontsRemoved != 1 || summary.HostScreensRemapped != 1 {
		t.Fatalf("unexpected import summary: %+v", summary)
	}

	// Create a Clearcote profile with a cached US/Chicago proxy health record
	proxyHealthBytes, _ := json.Marshal(ProxyIPHealthResult{
		ProxyId: "proxy-us-chi",
		Ok:      true,
		IP:      "203.0.113.77",
		Country: "US",
		City:    "Chicago",
		RawData: map[string]any{"timezone": "America/Chicago", "lat": "41.8781", "lon": "-87.6298"},
	})
	if err := app.browserMgr.ProxyDAO.Upsert(config.BrowserProxy{
		ProxyId:     "proxy-us-chi",
		ProxyName:   "US Residential",
		ProxyConfig: "http://127.0.0.1:19999",
	}); err != nil {
		t.Fatal(err)
	}
	if err := app.browserMgr.ProxyDAO.UpdateIPHealthResult("proxy-us-chi", string(proxyHealthBytes)); err != nil {
		t.Fatal(err)
	}

	pCC := &BrowserProfile{ProfileId: "new-cc-01", ProfileName: "New CC", CoreId: clearcoteCore.CoreId, ProxyId: "proxy-us-chi"}
	pFP := &BrowserProfile{ProfileId: "new-fp-01", ProfileName: "New FP", CoreId: fpCore.CoreId, ProxyId: "proxy-us-chi"}
	app.browserMgr.Profiles[pCC.ProfileId] = pCC
	app.browserMgr.Profiles[pFP.ProfileId] = pFP
	_ = app.browserMgr.ProfileDAO.Upsert(pCC)
	_ = app.browserMgr.ProfileDAO.Upsert(pFP)

	// Apply M2 template with registration_stealth + Proxy-Geo Sync to Clearcote profile
	appliedCC, err := app.BrowserProfileApplyFingerprintTemplate(ApplyFingerprintTemplateRequest{
		ProfileID:  pCC.ProfileId,
		TemplateID: "MLT-0099",
		Preset:     string(persona.PresetRegistrationStealth),
		ProxyGeoSync: persona.ProxyGeoSync{
			Timezone:    true,
			WebRTCIP:    true,
			Geolocation: true,
		},
	})
	if err != nil {
		t.Fatalf("ApplyFingerprintTemplate(CC) failed: %v", err)
	}
	if appliedCC.EncodedLen == 0 || appliedCC.EncodedLen > persona.MaxClearcoteEncodedProfileLen {
		t.Fatalf("invalid compiled encoded len: %d", appliedCC.EncodedLen)
	}

	// Build launch plan & run active persona launch hook -> MUST inject synchronized proxy timezone, WebRTC IP & geolocation!
	ccReport := app.buildBrowserFingerprintCapabilityReport(pCC.ProfileId, pCC.CoreId, pCC.FingerprintArgs)
	ccArgs, err := prepareClearcoteProfileArgs(pCC.FingerprintArgs, ccReport.LaunchArgs)
	if err != nil {
		t.Fatalf("prepareClearcoteProfileArgs failed: %v", err)
	}
	finalCC, err := app.applyActivePersonaLaunchPolicy(pCC, browserStartInput{ProfileID: pCC.ProfileId}, "http://127.0.0.1:19999", ccArgs)
	if err != nil {
		t.Fatalf("applyActivePersonaLaunchPolicy failed: %v", err)
	}
	joined := strings.Join(finalCC, " ")
	for _, want := range []string{
		"--fingerprint-profile=",
		"--disable-fingerprint-noise",
		"--storage-quota=250000",
		"--fingerprint-tls-profile=match-persona",
		"--disable-quic",
		"--timezone=America/Chicago",
		"--webrtc-ip=203.0.113.77",
		"--fingerprint-location=41.8781,-87.6298",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("Clearcote launch args missing %q: %v", want, finalCC)
		}
	}

	// Assign random unused template to fingerprint-chromium profile -> must pick k1-win-01 (unused!) and report DegradedFields
	appliedFP, err := app.BrowserProfileAssignRandomTemplate(AssignRandomTemplateRequest{
		ProfileID: pFP.ProfileId,
		Preset:    string(persona.PresetBalanced),
		ProxyGeoSync: persona.ProxyGeoSync{
			Timezone: true,
			WebRTCIP: true,
		},
	})
	if err != nil {
		t.Fatalf("AssignRandomTemplate(FP) failed: %v", err)
	}
	if appliedFP.Binding.TemplateID != "k1-win-01" {
		t.Fatalf("expected unused template k1-win-01 to be picked, got %s", appliedFP.Binding.TemplateID)
	}
	if len(appliedFP.DegradedFields) < 6 {
		t.Fatalf("expected DegradedFields for fingerprint-chromium, got %v", appliedFP.DegradedFields)
	}

	// Single-file import of valid K1 template via importFingerprintProfileFile must auto-convert (no longer blocked!)
	singleImported, err := app.importFingerprintProfileFile(filepath.Join(tplDir, "k1-win.json"))
	if err != nil {
		t.Fatalf("single-file import of valid K1 template failed: %v", err)
	}
	if singleImported.ConvertedFrom != "k1" || singleImported.TemplateID != "k1-win-01" {
		t.Fatalf("unexpected single import metadata: %+v", singleImported)
	}
}
