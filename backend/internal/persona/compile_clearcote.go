package persona

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

const MaxClearcoteEncodedProfileLen = 24000
const DefaultClearcoteStorageQuotaMB = 250000

// CompileClearcote compiles a sanitized Persona into a Clearcote v0.1.0-pre.23 official
// FingerprintProfile JSON (matching clearcote tools/fingerprint-collect/convert_dataset.py)
// plus coordinated native CLI switches according to CompileOptions.Preset.
func CompileClearcote(p Persona, opts CompileOptions) (ClearcoteCompileResult, error) {
	preset := NormalizeStealthPreset(string(opts.Preset))
	result := ClearcoteCompileResult{
		Preset:   preset,
		Args:     make([]string, 0, 20),
		Warnings: make([]string, 0),
	}

	tplVendor := p.GPU.VendorFamily
	if tplVendor == "" {
		tplVendor = ClassifyGPUVendor(p.GPU.Vendor, p.GPU.Renderer)
	}
	affinity := ScoreGPUAffinity(opts.HostGPUVendor, tplVendor)
	result.GPUAffinity = affinity

	disableGPU := opts.PreserveHostGPU ||
		(preset == PresetRegistrationStealth && !opts.ForceTemplateGPU && affinity < 100)
	result.GPUDisabled = disableGPU

	omitScreen := preset == PresetRegistrationStealth && !opts.ForceSpoofScreen
	result.ScreenOmitted = omitScreen

	profileObj := buildClearcoteProfileMap(p, opts, disableGPU, omitScreen)
	raw, encoded, trimmed, err := marshalAndBudgetClearcoteProfile(profileObj)
	if err != nil {
		return result, err
	}
	result.ProfileJSON = raw
	result.EncodedPayload = encoded
	result.EncodedLen = len(encoded)
	result.TrimmedFields = trimmed

	args := make([]string, 0, 20)

	// Clearcote's ApplyProfileOverride runs inside DerivePersona() which requires a non-zero --fingerprint seed.
	// In registration_stealth, --disable-fingerprint-noise turns off random farbling while keeping the profile active.
	seed := NormalizeSeedUint32(p.Seed, firstNonEmpty(opts.FallbackProfileID, p.TemplateID))
	args = append(args, fmt.Sprintf("--fingerprint=%d", seed))

	platform := normalizeOSFamily(p.OS.Family)
	if platform == "" {
		platform = "windows"
	}
	args = append(args, "--fingerprint-platform="+platform)

	if pv := normalizePlatformVersion(p); pv != "" {
		args = append(args, "--fingerprint-platform-version="+pv)
	}

	brand := normalizeClearcoteBrand(firstNonEmpty(p.Identity.Brand, p.Browser.Product))
	args = append(args, "--fingerprint-brand="+brand)
	if opts.LockTemplateVersion {
		if bv := firstNonEmpty(p.Browser.Version, p.Identity.UACH.UAFullVersion); bv != "" {
			args = append(args, "--fingerprint-brand-version="+bv)
		}
	}

	lang := strings.TrimSpace(p.I18n.Language)
	if lang == "" {
		lang = "en-US"
	}
	acceptLang := buildAcceptLangString(lang, p.I18n.Languages)
	args = append(args, "--lang="+lang)
	if acceptLang != "" {
		args = append(args, "--accept-lang="+acceptLang)
	}

	// Proxy-Geo sync (timezone, WebRTC egress IP, geolocation)
	tz := strings.TrimSpace(p.I18n.Timezone)
	if (opts.SyncProxyTimezone || p.ProxyGeoSync.Timezone) && strings.TrimSpace(opts.ProxyTimezone) != "" {
		tz = strings.TrimSpace(opts.ProxyTimezone)
	}
	if tz != "" {
		args = append(args, "--timezone="+tz)
	}

	webrtcIP := strings.TrimSpace(p.WebRTC.PublicIP)
	if (opts.SyncProxyWebRTCIP || p.ProxyGeoSync.WebRTCIP) && strings.TrimSpace(opts.ProxyExitIP) != "" {
		webrtcIP = strings.TrimSpace(opts.ProxyExitIP)
	}
	if webrtcIP != "" {
		args = append(args, "--webrtc-ip="+webrtcIP)
	}

	if (opts.SyncProxyLocation || p.ProxyGeoSync.Geolocation) && strings.TrimSpace(opts.ProxyLocation) != "" {
		args = append(args, "--fingerprint-location="+strings.TrimSpace(opts.ProxyLocation))
	}

	// Preset-specific anti-detection & coherence switches
	args = append(args, fmt.Sprintf("--storage-quota=%d", DefaultClearcoteStorageQuotaMB))
	args = append(args, "--fingerprint-tls-profile=match-persona")

	switch preset {
	case PresetRegistrationStealth:
		args = append(args, "--disable-fingerprint-noise")
		args = append(args, "--disable-quic")
		args = append(args, "--disable-non-proxied-udp")
		if disableGPU {
			args = append(args, "--disable-gpu-fingerprint")
		}
	case PresetBalanced:
		args = append(args, "--disable-canvas-noise")
		args = append(args, "--disable-quic")
		args = append(args, "--disable-non-proxied-udp")
		if disableGPU {
			args = append(args, "--disable-gpu-fingerprint")
		}
	case PresetHighIsolation:
		args = append(args, "--disable-non-proxied-udp")
		if p.Screen.Width > 0 && p.Screen.Height > 0 {
			args = append(args, fmt.Sprintf("--window-size=%d,%d", p.Screen.Width, p.Screen.Height))
		}
		if disableGPU {
			args = append(args, "--disable-gpu-fingerprint")
		}
	default:
		args = append(args, "--disable-non-proxied-udp")
	}

	if p.Pool == PoolP1CrossOSChromium {
		result.Warnings = append(result.Warnings, "当前模板属于跨 OS 实验池，在 Windows 宿主机下可能存在渲染或底层系统行为差异")
	}
	if disableGPU && preset == PresetRegistrationStealth && affinity < 100 {
		result.Warnings = append(result.Warnings, "模板 GPU 与宿主机显卡不同厂商，高信任注册模式已启用保真 GPU（--disable-gpu-fingerprint）以防渲染特征撕裂")
	}

	result.Args = dedupeLaunchArgs(args)
	return result, nil
}

func buildClearcoteProfileMap(p Persona, opts CompileOptions, disableGPU bool, omitScreen bool) map[string]any {
	sourceProduct := firstNonEmpty(strings.ToLower(strings.TrimSpace(p.Source.Product)), string(p.Format), "local")
	profile := map[string]any{
		"meta": map[string]any{
			"schema_version": 1,
			"source":         "ant-persona-" + sourceProduct,
			"template_id":    p.TemplateID,
			"chrome_version": nil,
		},
	}

	if p.Hardware.Concurrency > 0 {
		profile["hardware_concurrency"] = p.Hardware.Concurrency
	}
	if p.Hardware.DeviceMemoryGB > 0 {
		profile["device_memory"] = clampChromiumDeviceMemory(p.Hardware.DeviceMemoryGB)
	}

	// Navigator + UA-CH (omit version fields by default so Clearcote binary emits coherent native version)
	uachPlatform := normalizeUACHPlatform(firstNonEmpty(p.Identity.UACH.Platform, p.OS.Family))
	platformVersion := normalizePlatformVersion(p)
	arch := firstNonEmpty(p.Identity.UACH.Architecture, "x86")
	bitness := firstNonEmpty(p.Identity.UACH.Bitness, "64")
	highEntropy := map[string]any{
		"platform":        uachPlatform,
		"platformVersion": platformVersion,
		"architecture":    arch,
		"bitness":         bitness,
		"model":           p.Identity.UACH.Model,
		"wow64":           p.Identity.UACH.Wow64,
		"mobile":          p.Identity.UACH.Mobile,
	}
	uadata := map[string]any{
		"platform":     uachPlatform,
		"mobile":       p.Identity.UACH.Mobile,
		"high_entropy": highEntropy,
	}
	if opts.LockTemplateVersion {
		if p.Identity.UACH.UAFullVersion != "" {
			highEntropy["uaFullVersion"] = p.Identity.UACH.UAFullVersion
		}
		if len(p.Identity.UACH.Brands) > 0 {
			uadata["brands"] = p.Identity.UACH.Brands
			highEntropy["brands"] = p.Identity.UACH.Brands
		}
		if len(p.Identity.UACH.FullVersionList) > 0 {
			highEntropy["fullVersionList"] = p.Identity.UACH.FullVersionList
		}
	}
	nav := map[string]any{
		"uadata": uadata,
	}
	if p.OS.Platform != "" {
		nav["platform"] = p.OS.Platform
	}
	if p.I18n.Language != "" {
		nav["language"] = p.I18n.Language
	}
	if len(p.I18n.Languages) > 0 {
		nav["languages"] = p.I18n.Languages
	}
	profile["navigator"] = nav

	// Screen (omitted in registration_stealth unless ForceSpoofScreen)
	if !omitScreen && p.Screen.Width > 0 && p.Screen.Height > 0 {
		colorDepth := p.Screen.ColorDepth
		if colorDepth <= 0 {
			colorDepth = 24
		}
		pixelDepth := p.Screen.PixelDepth
		if pixelDepth <= 0 {
			pixelDepth = colorDepth
		}
		dpr := p.Screen.ScaleFactor
		if dpr <= 0 {
			dpr = 1.0
		}
		availW := p.Screen.AvailWidth
		if availW <= 0 || availW > p.Screen.Width {
			availW = p.Screen.Width
		}
		availH := p.Screen.AvailHeight
		if availH <= 0 || availH >= p.Screen.Height {
			if p.Screen.Height > 40 {
				availH = p.Screen.Height - 40
			} else {
				availH = p.Screen.Height
			}
		}
		profile["screen"] = map[string]any{
			"width":              p.Screen.Width,
			"height":             p.Screen.Height,
			"avail_width":        availW,
			"avail_height":       availH,
			"color_depth":        colorDepth,
			"pixel_depth":        pixelDepth,
			"device_pixel_ratio": dpr,
		}
	}

	// WebGL (matches Clearcote convert_dataset.py: webgl.webgl1 / webgl.webgl2 -> {parameters, extensions, debug})
	if !disableGPU {
		if webgl := buildClearcoteWebGLSection(p.GPU); webgl != nil {
			profile["webgl"] = webgl
		}
	}

	// Fonts (matches Clearcote convert_dataset.py: fonts -> {detected: [...], probed: null})
	if len(p.Fonts.List) > 0 {
		fontsCopy := make([]string, len(p.Fonts.List))
		copy(fontsCopy, p.Fonts.List)
		profile["fonts"] = map[string]any{
			"detected": fontsCopy,
			"probed":   nil,
		}
	}

	return profile
}

func buildClearcoteWebGLSection(gpu GPUSpec) map[string]any {
	hasAny := strings.TrimSpace(gpu.Vendor) != "" ||
		strings.TrimSpace(gpu.Renderer) != "" ||
		strings.TrimSpace(gpu.WebGL1.UnmaskedRenderer) != "" ||
		strings.TrimSpace(gpu.WebGL2.UnmaskedRenderer) != ""
	if !hasAny {
		return nil
	}

	buildOne := func(gl WebGLProfile, isWebGL2 bool) map[string]any {
		unmaskedVendor := firstNonEmpty(gl.UnmaskedVendor, gpu.Vendor)
		unmaskedRenderer := firstNonEmpty(gl.UnmaskedRenderer, gpu.Renderer)
		debug := map[string]any{
			"VENDOR":   firstNonEmpty(gl.Vendor, "WebKit"),
			"RENDERER": firstNonEmpty(gl.Renderer, "WebKit WebGL"),
		}
		if isWebGL2 {
			debug["VERSION"] = firstNonEmpty(gl.Version, "WebGL 2.0 (OpenGL ES 3.0 Chromium)")
			debug["SHADING_LANGUAGE_VERSION"] = firstNonEmpty(gl.ShadingLanguageVersion, "WebGL GLSL ES 3.00 (OpenGL ES GLSL ES 3.0 Chromium)")
		} else {
			debug["VERSION"] = firstNonEmpty(gl.Version, "WebGL 1.0 (OpenGL ES 2.0 Chromium)")
			debug["SHADING_LANGUAGE_VERSION"] = firstNonEmpty(gl.ShadingLanguageVersion, "WebGL GLSL ES 1.0 (OpenGL ES GLSL ES 1.0 Chromium)")
		}
		if unmaskedVendor != "" {
			debug["UNMASKED_VENDOR_WEBGL"] = unmaskedVendor
		}
		if unmaskedRenderer != "" {
			debug["UNMASKED_RENDERER_WEBGL"] = unmaskedRenderer
		}

		params := map[string]any{}
		for k, v := range gl.Parameters {
			params[k] = v
		}
		entry := map[string]any{
			"parameters": params,
			"debug":      debug,
		}
		if len(gl.Extensions) > 0 {
			exts := make([]string, len(gl.Extensions))
			copy(exts, gl.Extensions)
			entry["extensions"] = exts
		}
		return entry
	}

	return map[string]any{
		"webgl1": buildOne(gpu.WebGL1, false),
		"webgl2": buildOne(gpu.WebGL2, true),
	}
}

func marshalAndBudgetClearcoteProfile(profile map[string]any) ([]byte, string, []string, error) {
	trimmed := make([]string, 0)
	encode := func() ([]byte, string, error) {
		raw, err := json.Marshal(profile)
		if err != nil {
			return nil, "", err
		}
		var buf bytes.Buffer
		gw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		if err != nil {
			return nil, "", err
		}
		if _, err = gw.Write(raw); err != nil {
			return nil, "", err
		}
		if err = gw.Close(); err != nil {
			return nil, "", err
		}
		return raw, base64.StdEncoding.EncodeToString(buf.Bytes()), nil
	}

	raw, encoded, err := encode()
	if err != nil {
		return nil, "", trimmed, err
	}
	if len(encoded) <= MaxClearcoteEncodedProfileLen {
		return raw, encoded, trimmed, nil
	}

	// Step 1: cap fonts.detected to 120
	if fontsObj, ok := profile["fonts"].(map[string]any); ok {
		if detected, ok := fontsObj["detected"].([]string); ok && len(detected) > 120 {
			fontsObj["detected"] = detected[:120]
			trimmed = append(trimmed, "fonts.detected(120)")
			raw, encoded, err = encode()
			if err != nil || len(encoded) <= MaxClearcoteEncodedProfileLen {
				return raw, encoded, trimmed, err
			}
		}
	}

	// Step 2: cap fonts.detected to 60
	if fontsObj, ok := profile["fonts"].(map[string]any); ok {
		if detected, ok := fontsObj["detected"].([]string); ok && len(detected) > 60 {
			fontsObj["detected"] = detected[:60]
			trimmed = append(trimmed, "fonts.detected(60)")
			raw, encoded, err = encode()
			if err != nil || len(encoded) <= MaxClearcoteEncodedProfileLen {
				return raw, encoded, trimmed, err
			}
		}
	}

	// Step 3: drop secondary WebGL extension lists (keep debug & parameters)
	if webglObj, ok := profile["webgl"].(map[string]any); ok {
		for _, key := range []string{"webgl2", "webgl1"} {
			if gl, ok := webglObj[key].(map[string]any); ok {
				if _, hasExt := gl["extensions"]; hasExt {
					delete(gl, "extensions")
					trimmed = append(trimmed, "webgl."+key+".extensions")
				}
			}
		}
		raw, encoded, err = encode()
		if err != nil || len(encoded) <= MaxClearcoteEncodedProfileLen {
			return raw, encoded, trimmed, err
		}
	}

	// Step 4: drop fonts section completely if still above budget
	if _, hasFonts := profile["fonts"]; hasFonts {
		delete(profile, "fonts")
		trimmed = append(trimmed, "fonts")
		raw, encoded, err = encode()
		if err != nil || len(encoded) <= MaxClearcoteEncodedProfileLen {
			return raw, encoded, trimmed, err
		}
	}

	return nil, "", trimmed, fmt.Errorf("Clearcote Profile 编码后仍超过 %d 字符上限（实际 %d）", MaxClearcoteEncodedProfileLen, len(encoded))
}

func clampChromiumDeviceMemory(gb float64) float64 {
	// Chromium spec buckets: 0.25, 0.5, 1, 2, 4, 8 (hard ceiling 8 GB).
	switch {
	case gb >= 8:
		return 8
	case gb >= 4:
		return 4
	case gb >= 2:
		return 2
	case gb >= 1:
		return 1
	case gb >= 0.5:
		return 0.5
	default:
		return 0.25
	}
}

func normalizeUACHPlatform(raw string) string {
	switch normalizeOSFamily(raw) {
	case "windows":
		return "Windows"
	case "macos":
		return "macOS"
	case "linux":
		return "Linux"
	case "android":
		return "Android"
	default:
		return firstNonEmpty(raw, "Windows")
	}
}

func normalizePlatformVersion(p Persona) string {
	pv := strings.TrimSpace(firstNonEmpty(p.Identity.UACH.PlatformVersion, p.OS.Version))
	if pv != "" && strings.Count(pv, ".") == 1 {
		pv += ".0"
	}
	return pv
}

func normalizeClearcoteBrand(raw string) string {
	switch normalizeBrowserFamily(raw) {
	case "edge":
		return "Edge"
	case "opera":
		return "Opera"
	case "vivaldi":
		return "Vivaldi"
	default:
		return "Chrome"
	}
}

func buildAcceptLangString(primary string, list []string) string {
	seen := make(map[string]struct{}, len(list)+1)
	out := make([]string, 0, len(list)+1)
	add := func(item string) {
		item = strings.TrimSpace(item)
		if item == "" {
			return
		}
		k := strings.ToLower(item)
		if _, ok := seen[k]; ok {
			return
		}
		seen[k] = struct{}{}
		out = append(out, item)
	}
	if len(list) > 0 {
		for _, item := range list {
			add(item)
		}
	} else {
		add(primary)
		if idx := strings.IndexByte(primary, '-'); idx > 0 {
			add(primary[:idx])
		}
	}
	return strings.Join(out, ",")
}

func dedupeLaunchArgs(args []string) []string {
	idxByKey := make(map[string]int, len(args))
	out := make([]string, 0, len(args))
	for _, arg := range args {
		arg = strings.TrimSpace(arg)
		if arg == "" {
			continue
		}
		key := arg
		if eq := strings.IndexByte(arg, '='); eq > 0 {
			key = strings.ToLower(arg[:eq])
		} else {
			key = strings.ToLower(arg)
		}
		if pos, exists := idxByKey[key]; exists {
			out[pos] = arg
			continue
		}
		idxByKey[key] = len(out)
		out = append(out, arg)
	}
	return out
}
