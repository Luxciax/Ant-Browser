package persona

import (
	"fmt"
	"math"
	"strings"
)

func Validate(p Persona, opts ValidateOptions) ValidationResult {
	result := ValidationResult{
		OK:       true,
		Errors:   make([]ValidationError, 0),
		Warnings: make([]ValidationError, 0),
	}

	add := func(field, rule, message string) {
		issue := ValidationError{
			Field:   field,
			Rule:    rule,
			Message: message,
		}
		if opts.LegacyWarnOnly {
			result.Warnings = append(result.Warnings, issue)
			return
		}
		result.Errors = append(result.Errors, issue)
		result.OK = false
	}

	// 1. OS vs UA-CH / navigator.platform consistency
	osFamily := normalizeOSFamily(p.OS.Family)
	uaPlatform := normalizeOSFamily(p.Identity.UACH.Platform)
	if osFamily != "" && uaPlatform != "" && osFamily != uaPlatform {
		add(
			"identity.ua_ch.platform",
			"os_ua_ch_mismatch",
			fmt.Sprintf("操作系统家族 %q 与 UA-CH 平台 %q 不一致", p.OS.Family, p.Identity.UACH.Platform),
		)
	}
	if osFamily != "" && strings.TrimSpace(p.OS.Platform) != "" {
		navPlat := normalizeOSFamily(p.OS.Platform)
		if navPlat == "windows" || navPlat == "macos" || navPlat == "linux" {
			if navPlat != osFamily {
				add(
					"os.platform",
					"os_ua_ch_mismatch",
					fmt.Sprintf("操作系统家族 %q 与 navigator.platform %q 不一致", p.OS.Family, p.OS.Platform),
				)
			}
		}
	}

	// 2. Locked template Chrome major version vs bound kernel major version
	if opts.LockTemplateVersion && opts.CoreMajor > 0 && p.Browser.Major > 0 && p.Browser.Major != opts.CoreMajor {
		add(
			"browser.major",
			"kernel_version_mismatch",
			fmt.Sprintf("模板浏览器主版本为 %d，与当前内核主版本 %d 不一致", p.Browser.Major, opts.CoreMajor),
		)
	}

	// 3. Cross-OS font pollution (Windows profile containing Apple/macOS/Linux-exclusive fonts)
	if osFamily == "windows" && len(p.Fonts.List) > 0 {
		polluted := make([]string, 0, 3)
		pollutedCount := 0
		for _, font := range p.Fonts.List {
			if IsDisallowedWindowsFont(font) {
				pollutedCount++
				if len(polluted) < 3 {
					polluted = append(polluted, font)
				}
			}
		}
		if pollutedCount > 0 {
			add(
				"fonts.list",
				"cross_os_font_pollution",
				fmt.Sprintf("Windows 模板中存在 %d 个跨系统/Apple 字体（如 %s）", pollutedCount, strings.Join(polluted, ", ")),
			)
		}
	}

	// 4. Screen geometry validity
	screen := p.Screen
	if screen.Width <= 0 ||
		screen.Height <= 0 ||
		screen.AvailWidth > screen.Width ||
		(screen.AvailHeight > 0 && screen.AvailHeight >= screen.Height) ||
		screen.ScaleFactor <= 0 ||
		math.IsNaN(screen.ScaleFactor) ||
		math.IsInf(screen.ScaleFactor, 0) {
		add(
			"screen",
			"screen_geometry_invalid",
			fmt.Sprintf("屏幕几何数据无效：%dx%d（可用 %dx%d，DPR=%g）", screen.Width, screen.Height, screen.AvailWidth, screen.AvailHeight, screen.ScaleFactor),
		)
	}

	// 5. Hardware concurrency / memory tier coherence
	concurrency := p.Hardware.Concurrency
	memory := p.Hardware.DeviceMemoryGB
	switch {
	case concurrency < 1 || concurrency > 128:
		add(
			"hardware.concurrency",
			"hardware_tier_invalid",
			fmt.Sprintf("CPU 核心数 %d 超出允许范围 1-128", concurrency),
		)
	case math.IsNaN(memory) || math.IsInf(memory, 0) || memory < 0:
		add(
			"hardware.device_memory_gb",
			"hardware_tier_invalid",
			fmt.Sprintf("设备内存 %g GB 无效", memory),
		)
	case concurrency >= 32 && memory > 0 && memory < 8:
		add(
			"hardware.device_memory_gb",
			"hardware_tier_invalid",
			fmt.Sprintf("CPU 核心数为 %d 时，设备内存 %g GB 低于合理档位 8 GB", concurrency, memory),
		)
	case concurrency >= 16 && memory > 0 && memory < 4:
		add(
			"hardware.device_memory_gb",
			"hardware_tier_invalid",
			fmt.Sprintf("CPU 核心数为 %d 时，设备内存 %g GB 低于合理档位 4 GB", concurrency, memory),
		)
	}

	// 6. Proxy configured without WebRTC non-proxied UDP protection
	if opts.ProxyConfigured && strings.EqualFold(strings.TrimSpace(p.WebRTC.Mode), "off") {
		add(
			"webrtc.mode",
			"proxy_webrtc_leak",
			"已配置代理，但 WebRTC 保护为 off，存在真实/内网 IP 泄露风险",
		)
	}

	return result
}
