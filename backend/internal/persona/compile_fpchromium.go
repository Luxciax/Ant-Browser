package persona

import (
	"fmt"
	"strings"
)

var fpChromiumDegradedFields = []string{
	"gpu_vendor",
	"gpu_renderer",
	"webgl_params",
	"device_memory",
	"screen_geometry",
	"device_pixel_ratio",
	"fonts",
	"webrtc_ip",
	"storage_quota",
	"intl_locale",
}

// CompileFingerprintChromium maps all fields natively supported by fingerprint-chromium 150
// and explicitly reports unsupported fields in DegradedFields so UI/diagnostics stay transparent.
func CompileFingerprintChromium(p Persona, opts CompileOptions) FPChromiumCompileResult {
	preset := NormalizeStealthPreset(string(opts.Preset))
	result := FPChromiumCompileResult{
		Preset:         preset,
		Args:           make([]string, 0, 14),
		AppliedFields:  make([]string, 0, 10),
		DegradedFields: append([]string{}, fpChromiumDegradedFields...),
		Warnings:       make([]string, 0, 3),
	}

	seed := NormalizeSeedUint32(p.Seed, firstNonEmpty(opts.FallbackProfileID, p.TemplateID))
	args := make([]string, 0, 14)
	args = append(args, fmt.Sprintf("--fingerprint=%d", seed))
	result.AppliedFields = append(result.AppliedFields, "seed")

	rawBrand := firstNonEmpty(p.Identity.Brand, p.Browser.Product)
	brand := normalizeFPChromiumBrand(rawBrand)
	if rawBrand != "" && !strings.EqualFold(rawBrand, brand) && !strings.EqualFold(normalizeBrowserFamily(rawBrand), "chromium") {
		result.Warnings = append(result.Warnings, fmt.Sprintf("fingerprint-chromium 不支持品牌 %q，已回退为 %s", rawBrand, brand))
	}
	args = append(args, "--fingerprint-brand="+brand)
	result.AppliedFields = append(result.AppliedFields, "brand")

	if opts.LockTemplateVersion {
		if bv := firstNonEmpty(p.Browser.Version, p.Identity.UACH.UAFullVersion); bv != "" {
			args = append(args, "--fingerprint-brand-version="+bv)
			result.AppliedFields = append(result.AppliedFields, "brand_version")
		}
	}

	platform := normalizeOSFamily(p.OS.Family)
	if platform != "windows" && platform != "macos" && platform != "linux" {
		if platform != "" {
			result.Warnings = append(result.Warnings, fmt.Sprintf("fingerprint-chromium 仅支持桌面平台，%q 已回退为 windows", platform))
		}
		platform = "windows"
	}
	args = append(args, "--fingerprint-platform="+platform)
	result.AppliedFields = append(result.AppliedFields, "platform")

	if pv := normalizePlatformVersion(p); pv != "" {
		args = append(args, "--fingerprint-platform-version="+pv)
		result.AppliedFields = append(result.AppliedFields, "platform_version")
	}

	if p.Hardware.Concurrency > 0 {
		args = append(args, fmt.Sprintf("--fingerprint-hardware-concurrency=%d", p.Hardware.Concurrency))
		result.AppliedFields = append(result.AppliedFields, "hardware_concurrency")
	}

	lang := strings.TrimSpace(p.I18n.Language)
	if lang == "" {
		lang = "en-US"
	}
	acceptLang := buildAcceptLangString(lang, p.I18n.Languages)
	if acceptLang == "" {
		acceptLang = lang
	}
	// Note: fingerprint-chromium 150.0.7871.186 crashes the renderer on Canvas2D readback
	// (toDataURL / getImageData) when --lang differs from host locale while --fingerprint noise
	// is active. Passing --accept-lang alone sets navigator.language, navigator.languages,
	// HTTP Accept-Language, and all 5 execution contexts (including ServiceWorker) cleanly.
	args = append(args, "--accept-lang="+acceptLang)
	result.AppliedFields = append(result.AppliedFields, "language", "accept_language")

	tz := strings.TrimSpace(p.I18n.Timezone)
	if (opts.SyncProxyTimezone || p.ProxyGeoSync.Timezone) && strings.TrimSpace(opts.ProxyTimezone) != "" {
		tz = strings.TrimSpace(opts.ProxyTimezone)
	}
	if tz != "" {
		args = append(args, "--timezone="+tz)
		result.AppliedFields = append(result.AppliedFields, "timezone")
	}

	if preset != PresetRegistrationStealth && p.Screen.Width > 0 && p.Screen.Height > 0 {
		args = append(args, fmt.Sprintf("--window-size=%d,%d", p.Screen.Width, p.Screen.Height))
		result.AppliedFields = append(result.AppliedFields, "window_size")
	}

	switch strings.ToLower(strings.TrimSpace(p.WebRTC.Mode)) {
	case "default_public_interface_only", "default_public_and_private_interfaces":
		args = append(args, "--webrtc-ip-handling-policy="+strings.ToLower(strings.TrimSpace(p.WebRTC.Mode)))
		result.AppliedFields = append(result.AppliedFields, "webrtc_policy")
	case "off":
		// explicitly disabled
	default:
		args = append(args, "--disable-non-proxied-udp")
		result.AppliedFields = append(result.AppliedFields, "webrtc_policy")
	}

	if preset == PresetRegistrationStealth {
		args = append(args, "--disable-spoofing=canvas,audio")
		result.AppliedFields = append(result.AppliedFields, "disable_spoofing")
	}

	result.Warnings = append(result.Warnings, "fingerprint-chromium 不支持按模板精确覆写 GPU/WebGL 参数、RAM、独立屏幕/DPR、字体列表与 WebRTC 出口 IP；如需完整模板保真度请切换至 Clearcote 内核")
	result.Args = dedupeLaunchArgs(args)
	return result
}

func normalizeFPChromiumBrand(raw string) string {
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
