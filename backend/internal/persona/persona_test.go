package persona

import (
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
)

func TestParseAndSanitizeK1M1M2(t *testing.T) {
	k1Raw := []byte(`{
		"schema_version": 1,
		"template_id": "kameleo-derived-0923",
		"source": {"product":"kameleo","hc_source":"estimated","device_type":"desktop"},
		"os": {"family":"windows","version":"11.0","arch":"x86_64","platform":"Win32"},
		"identity": {
			"brand":"Chrome",
			"user_agent":"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/155.0.0.0 Safari/537.36",
			"ua_ch":{"platform":"Windows","platformVersion":"11.0.0","architecture":"x86","bitness":"64","mobile":false,"brands":[{"brand":"Google Chrome","version":"155"}],"uaFullVersion":"155.0.8059.40"}
		},
		"hardware":{"concurrency":16,"device_memory_gb":16},
		"screen":{"width":3440,"height":1440,"availWidth":3440,"availHeight":1400,"colorDepth":24,"scaleFactor":1},
		"i18n":{"language":"en-US","languages":["en-US","en"],"timezone":null},
		"fonts":{"mode":"fingerprint_list","list":["Arial","Apple Braille Outline 6 Dot","Bodoni 72","Segoe UI","Arial"],"count":5},
		"gpu":{"mode":"fingerprint_webglMeta","vendor":"Google Inc. (NVIDIA)","renderer":"ANGLE (NVIDIA, NVIDIA GeForce RTX 3070 Direct3D11)"},
		"webrtc":{"mode":"disable_non_proxied_udp","public_ip":null},
		"seed": 4192404240,
		"proxy_geo_sync":{"timezone":true},
		"browser":{"product":"chrome","major":155,"version":"155.0.8059.40"}
	}`)

	p, err := ParseTemplateBytes(k1Raw, "kameleo-derived-0923.json")
	if err != nil {
		t.Fatalf("parse K1 failed: %v", err)
	}
	if p.Format != FormatK1 || p.Pool != PoolP0WindowsChromium {
		t.Fatalf("unexpected K1 format/pool: %s / %s", p.Format, p.Pool)
	}
	if p.GPU.VendorFamily != "nvidia" {
		t.Fatalf("expected nvidia vendor family, got %q", p.GPU.VendorFamily)
	}

	cleaned, report := Sanitize(p, SanitizeOptions{TrimWhitespace: true, CoreMajor: 150})
	if report.AppleFontsRemoved != 2 || report.DuplicateFontsRemoved != 1 {
		t.Fatalf("unexpected font clean report: %+v", report)
	}
	for _, f := range cleaned.Fonts.List {
		if IsDisallowedWindowsFont(f) {
			t.Fatalf("disallowed font remained: %q", f)
		}
	}
	if !report.VersionAligned {
		t.Fatal("expected VersionAligned=true")
	}

	// M2 sample with host screen leak 1707x960@1.5 and full WebGL1/2 params
	m2Raw := []byte(`{
		"schema_version": 1,
		"template_id": "MLT-0105",
		"sample_id": "ML-0105",
		"source": "morelogin",
		"day": "2026-10-31",
		"confidence": "preliminary",
		"created_env": true,
		"fixed": {
			"os_family":"windows","browser_family":"chromium","platform":"Win32",
			"userAgent":"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/152.0.0.0 Safari/537.36",
			"ua_ch":{"platform":"Windows","platformVersion":"10.0.0","architecture":"x86","bitness":"64","mobile":false,"uaFullVersion":"152.0.7977.65"},
			"language":"en-US","languages":["en-US","en"],"timezone":"America/Los_Angeles","timezoneOffset":420,
			"hardwareConcurrency":32,"deviceMemory":8,
			"screen":{"width":1707,"height":960,"availWidth":1707,"availHeight":912,"colorDepth":24,"pixelDepth":24,"devicePixelRatio":1.5},
			"gpu":{
				"webgl1":{"available":true,"vendor":"WebKit","renderer":"WebKit WebGL","unmaskedVendor":"Google Inc. (NVIDIA)","unmaskedRenderer":"ANGLE (NVIDIA, GTX 750 Ti)","maxTextureSize":16384,"maxRenderbufferSize":16384,"maxVertexAttribs":16,"maxCombinedTextureImageUnits":32,"extensions":["ANGLE_instanced_arrays","EXT_blend_minmax"]},
				"webgl2":{"available":true,"webgl2":true,"vendor":"WebKit","renderer":"WebKit WebGL","unmaskedVendor":"Google Inc. (NVIDIA)","unmaskedRenderer":"ANGLE (NVIDIA, GTX 750 Ti)","maxTextureSize":16384,"extensions":["EXT_clip_control"]},
				"raw_provider":"Google Inc. (NVIDIA)","raw_render":"ANGLE (NVIDIA, GTX 750 Ti)"
			}
		},
		"seed": {"mixture_key":"abc"}
	}`)

	mp, err := ParseTemplateBytes(m2Raw, "MLT-0105.json")
	if err != nil {
		t.Fatalf("parse M2 failed: %v", err)
	}
	if mp.Format != FormatM2 || mp.Pool != PoolP0WindowsChromium || mp.Browser.Major != 152 {
		t.Fatalf("unexpected M2 parsed: format=%s pool=%s major=%d", mp.Format, mp.Pool, mp.Browser.Major)
	}
	if mp.GPU.WebGL1.Parameters["MAX_TEXTURE_SIZE"] != 16384 {
		t.Fatalf("expected MAX_TEXTURE_SIZE=16384, got %+v", mp.GPU.WebGL1.Parameters)
	}

	mClean, mRep := Sanitize(mp, SanitizeOptions{TrimWhitespace: true, CoreMajor: 150})
	if !mRep.HostScreenRemapped {
		t.Fatal("expected MoreLogin 1707x960@1.5 host screen to be remapped")
	}
	if mClean.Screen.Width == 1707 && mClean.Screen.Height == 960 {
		t.Fatalf("host screen leak persisted: %+v", mClean.Screen)
	}
	if !mRep.FontsSynthesized || len(mClean.Fonts.List) < 60 {
		t.Fatalf("expected synthesized Windows fonts, got %+v len=%d", mRep, len(mClean.Fonts.List))
	}
}

func TestValidatorSixRulesAndLegacyWarnOnly(t *testing.T) {
	bad := Persona{
		OS:       OSSpec{Family: "windows", Platform: "MacIntel"},
		Identity: IdentitySpec{UACH: UACHSpec{Platform: "macOS"}},
		Browser:  BrowserSpec{Major: 155},
		Fonts:    FontsSpec{List: []string{"Arial", "Apple Color Emoji"}},
		Screen:   ScreenSpec{Width: 1920, Height: 1080, AvailWidth: 2000, AvailHeight: 1080, ScaleFactor: 1},
		Hardware: HardwareSpec{Concurrency: 32, DeviceMemoryGB: 2},
		WebRTC:   WebRTCSpec{Mode: "off"},
	}
	opts := ValidateOptions{CoreMajor: 150, LockTemplateVersion: true, ProxyConfigured: true}
	res := Validate(bad, opts)
	if res.OK {
		t.Fatal("expected validation failure")
	}
	rules := map[string]bool{}
	for _, e := range res.Errors {
		rules[e.Rule] = true
	}
	for _, want := range []string{
		"os_ua_ch_mismatch",
		"kernel_version_mismatch",
		"cross_os_font_pollution",
		"screen_geometry_invalid",
		"hardware_tier_invalid",
		"proxy_webrtc_leak",
	} {
		if !rules[want] {
			t.Fatalf("missing expected rule %q in %+v", want, res.Errors)
		}
	}

	// LegacyWarnOnly must not block startup
	opts.LegacyWarnOnly = true
	legacyRes := Validate(bad, opts)
	if !legacyRes.OK || len(legacyRes.Errors) != 0 || len(legacyRes.Warnings) < 6 {
		t.Fatalf("LegacyWarnOnly should pass with warnings, got %+v", legacyRes)
	}
}

func TestCompileClearcotePresetsAndBudget(t *testing.T) {
	hugeFonts := make([]string, 0, 1200)
	for i := 0; i < 1200; i++ {
		hugeFonts = append(hugeFonts, "Custom Windows Font Family Long Name Variant "+strings.Repeat("X", 24)+string(rune('A'+(i%26))))
	}
	p := Persona{
		TemplateID: "tpl-budget",
		Format:     FormatM2,
		Pool:       PoolP0WindowsChromium,
		Source:     SourceSpec{Product: "morelogin"},
		OS:         OSSpec{Family: "windows", Version: "11.0", Platform: "Win32"},
		Identity:   IdentitySpec{Brand: "Chrome", UACH: UACHSpec{Platform: "Windows", PlatformVersion: "11.0.0", Architecture: "x86", Bitness: "64", UAFullVersion: "152.0.7977.65"}},
		Browser:    BrowserSpec{Product: "chrome", Major: 152, Version: "152.0.7977.65"},
		Hardware:   HardwareSpec{Concurrency: 12, DeviceMemoryGB: 16},
		Screen:     ScreenSpec{Width: 1920, Height: 1080, AvailWidth: 1920, AvailHeight: 1040, ColorDepth: 24, PixelDepth: 24, ScaleFactor: 1},
		I18n:       I18nSpec{Language: "en-US", Languages: []string{"en-US", "en"}},
		Fonts:      FontsSpec{List: hugeFonts, Count: len(hugeFonts)},
		GPU: GPUSpec{
			Vendor: "Google Inc. (NVIDIA)", Renderer: "ANGLE (NVIDIA, RTX 3070)", VendorFamily: "nvidia",
			WebGL1: WebGLProfile{UnmaskedVendor: "Google Inc. (NVIDIA)", UnmaskedRenderer: "ANGLE (NVIDIA, RTX 3070)", Parameters: map[string]float64{"MAX_TEXTURE_SIZE": 16384}, Extensions: []string{"EXT_blend_minmax"}},
			WebGL2: WebGLProfile{UnmaskedVendor: "Google Inc. (NVIDIA)", UnmaskedRenderer: "ANGLE (NVIDIA, RTX 3070)", Parameters: map[string]float64{"MAX_TEXTURE_SIZE": 16384}},
		},
		ProxyGeoSync: ProxyGeoSync{Timezone: true, WebRTCIP: true},
	}

	// 1. registration_stealth with cross-vendor host GPU (intel vs nvidia)
	regRes, err := CompileClearcote(p, CompileOptions{
		Preset:            PresetRegistrationStealth,
		CoreMajor:         150,
		HostGPUVendor:     "intel",
		SyncProxyTimezone: true,
		SyncProxyWebRTCIP: true,
		ProxyTimezone:     "America/New_York",
		ProxyExitIP:       "198.51.100.42",
	})
	if err != nil {
		t.Fatalf("CompileClearcote registration_stealth failed: %v", err)
	}
	if regRes.EncodedLen > MaxClearcoteEncodedProfileLen {
		t.Fatalf("encoded len %d exceeded budget %d", regRes.EncodedLen, MaxClearcoteEncodedProfileLen)
	}
	if !regRes.GPUDisabled || !regRes.ScreenOmitted {
		t.Fatalf("expected GPUDisabled=true and ScreenOmitted=true for cross-vendor registration_stealth: %+v", regRes)
	}
	joined := strings.Join(regRes.Args, " ")
	for _, want := range []string{
		"--disable-fingerprint-noise",
		"--disable-gpu-fingerprint",
		"--storage-quota=250000",
		"--fingerprint-tls-profile=match-persona",
		"--disable-quic",
		"--disable-non-proxied-udp",
		"--timezone=America/New_York",
		"--webrtc-ip=198.51.100.42",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing switch %q in args: %v", want, regRes.Args)
		}
	}
	if strings.Contains(joined, "--fingerprint-brand-version=") {
		t.Fatalf("must not emit template brand-version when LockTemplateVersion=false: %v", regRes.Args)
	}

	// Verify gzip+base64 round-trip JSON matches Clearcote schema & omits version + screen + webgl (when GPUDisabled)
	var decoded map[string]any
	rawBytes, err := decodeGzipBase64(regRes.EncodedPayload)
	if err != nil {
		t.Fatalf("decode payload failed: %v", err)
	}
	if err := json.Unmarshal(rawBytes, &decoded); err != nil {
		t.Fatalf("unmarshal decoded JSON failed: %v", err)
	}
	if decoded["device_memory"].(float64) != 8 {
		t.Fatalf("expected device_memory clamped to 8, got %v", decoded["device_memory"])
	}
	if _, hasScreen := decoded["screen"]; hasScreen {
		t.Fatal("registration_stealth must omit screen by default")
	}
	if _, hasWebGL := decoded["webgl"]; hasWebGL {
		t.Fatal("GPUDisabled must omit webgl")
	}

	// 2. balanced with matching NVIDIA host GPU -> includes screen & webgl
	balRes, err := CompileClearcote(p, CompileOptions{
		Preset:        PresetBalanced,
		CoreMajor:     150,
		HostGPUVendor: "nvidia",
	})
	if err != nil {
		t.Fatalf("CompileClearcote balanced failed: %v", err)
	}
	if balRes.GPUDisabled || balRes.ScreenOmitted {
		t.Fatalf("balanced with matched GPU should include GPU & screen: %+v", balRes)
	}
	balJoined := strings.Join(balRes.Args, " ")
	if !strings.Contains(balJoined, "--disable-canvas-noise") || !strings.Contains(balJoined, "--fingerprint=") {
		t.Fatalf("balanced args missing expected switches: %v", balRes.Args)
	}

	// 3. fingerprint-chromium compilation
	fpRes := CompileFingerprintChromium(p, CompileOptions{
		Preset:            PresetBalanced,
		CoreMajor:         150,
		SyncProxyTimezone: true,
		ProxyTimezone:     "Europe/London",
	})
	fpJoined := strings.Join(fpRes.Args, " ")
	if !strings.Contains(fpJoined, "--fingerprint-hardware-concurrency=12") || !strings.Contains(fpJoined, "--timezone=Europe/London") {
		t.Fatalf("unexpected fp-chromium args: %v", fpRes.Args)
	}
	if strings.Contains(fpJoined, "--fingerprint-gpu-vendor") || strings.Contains(fpJoined, "--fingerprint-profile") {
		t.Fatalf("fp-chromium args leaked unsupported Clearcote switches: %v", fpRes.Args)
	}
	if len(fpRes.DegradedFields) < 6 {
		t.Fatalf("expected degraded fields listed, got %v", fpRes.DegradedFields)
	}
}

func TestLocalReverseCorpusFullConversion(t *testing.T) {
	const corpusDir = `D:\逆向\指纹浏览器`
	if _, err := os.Stat(corpusDir); err != nil {
		t.Skipf("local reverse corpus not present at %s: %v", corpusDir, err)
	}

	items, issues, err := ScanTemplateDirectory(corpusDir)
	if err != nil {
		t.Fatalf("ScanTemplateDirectory failed: %v", err)
	}
	if len(issues) != 0 {
		t.Fatalf("expected 0 parse issues across 1,162 templates, got %d: first=%+v", len(issues), issues[0])
	}
	if len(items) != 1162 {
		t.Fatalf("expected 1162 templates, got %d", len(items))
	}

	var p0, p1, excluded []Persona
	var appleCleanedTotal, hostScreenRemapped, maxEncodedLen int
	for _, rawP := range items {
		switch rawP.Pool {
		case PoolP0WindowsChromium:
			p0 = append(p0, rawP)
		case PoolP1CrossOSChromium:
			p1 = append(p1, rawP)
		case PoolExcluded:
			excluded = append(excluded, rawP)
		}
	}
	if len(p0) != 374 || len(p1) != 262 || len(excluded) != 526 {
		t.Fatalf("unexpected pool breakdown: P0=%d P1=%d Excluded=%d (want 374/262/526)", len(p0), len(p1), len(excluded))
	}

	sanitizedP0 := make([]Persona, 0, len(p0))
	for _, item := range p0 {
		if isSoftwareGPURenderer(item.GPU.Renderer) {
			t.Fatalf("software GPU renderer %q leaked into P0 for %s", item.GPU.Renderer, item.TemplateID)
		}
		clean, rep := Sanitize(item, SanitizeOptions{TrimWhitespace: true, CoreMajor: 150})
		appleCleanedTotal += rep.AppleFontsRemoved
		if rep.HostScreenRemapped {
			hostScreenRemapped++
		}

		// Zero Apple/macOS fonts remaining on Windows
		for _, f := range clean.Fonts.List {
			if IsDisallowedWindowsFont(f) {
				t.Fatalf("template %s still has disallowed Windows font %q", clean.TemplateID, f)
			}
		}

		// MoreLogin 1707x960@1.5 host leak fully remediated
		if (clean.Format == FormatM1 || clean.Format == FormatM2) && clean.Screen.Width == 1707 && clean.Screen.Height == 960 {
			t.Fatalf("MoreLogin template %s still has 1707x960 host screen leak", clean.TemplateID)
		}

		// Validation passes with 0 errors
		vres := Validate(clean, ValidateOptions{CoreMajor: 150, ProxyConfigured: true})
		if !vres.OK {
			t.Fatalf("sanitized P0 template %s failed validation: %+v", clean.TemplateID, vres.Errors)
		}

		// Clearcote Balanced & RegistrationStealth compile <= 24,000 chars
		for _, preset := range []StealthPreset{PresetRegistrationStealth, PresetBalanced, PresetHighIsolation} {
			cres, err := CompileClearcote(clean, CompileOptions{Preset: preset, CoreMajor: 150})
			if err != nil {
				t.Fatalf("CompileClearcote(%s, %s) failed: %v", clean.TemplateID, preset, err)
			}
			if cres.EncodedLen > MaxClearcoteEncodedProfileLen {
				t.Fatalf("template %s (%s) encoded len %d > %d", clean.TemplateID, preset, cres.EncodedLen, MaxClearcoteEncodedProfileLen)
			}
			if cres.EncodedLen > maxEncodedLen {
				maxEncodedLen = cres.EncodedLen
			}
		}

		// fingerprint-chromium compiles cleanly
		fpres := CompileFingerprintChromium(clean, CompileOptions{Preset: PresetBalanced, CoreMajor: 150})
		if len(fpres.Args) == 0 {
			t.Fatalf("CompileFingerprintChromium(%s) produced empty args", clean.TemplateID)
		}

		sanitizedP0 = append(sanitizedP0, clean)
	}

	uniqueP0, dupGroups := DeduplicatePersonas(sanitizedP0)
	if len(uniqueP0) < 360 {
		t.Fatalf("expected >= 360 unique P0 personas after dedup, got %d", len(uniqueP0))
	}
	if hostScreenRemapped != 105 {
		t.Fatalf("expected all 105 MoreLogin templates remapped from 1707x960@1.5, got %d", hostScreenRemapped)
	}
	t.Logf("FULL CORPUS VERIFIED: total=1162 (P0=%d unique=%d dupGroups=%d, P1=%d, Excluded=%d), appleFontsStripped=%d, moreloginHostScreensFixed=%d, maxClearcoteEncodedLen=%d/%d",
		len(p0), len(uniqueP0), len(dupGroups), len(p1), len(excluded), appleCleanedTotal, hostScreenRemapped, maxEncodedLen, MaxClearcoteEncodedProfileLen)
}

func decodeGzipBase64(encoded string) ([]byte, error) {
	compressed, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	r, err := gzip.NewReader(strings.NewReader(string(compressed)))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}
