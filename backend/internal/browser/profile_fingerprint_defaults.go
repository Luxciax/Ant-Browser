package browser

import "strings"

var effectiveRuntimeFingerprintArgs = []string{
	"--disable-non-proxied-udp",
	"--fingerprinting-canvas-image-data-noise",
	"--fingerprinting-client-rects-noise",
}

// A legacy profile has no noise choice of its own. Respect explicit settings
// when migrating it instead of unconditionally injecting enabled switches.
func (m *Manager) upgradeProfileFingerprintArgs(args []string) []string {
	upgraded := upgradeLegacyMinimalFingerprintArgs(args)
	if len(upgraded) == len(args) || m.Config == nil {
		return upgraded
	}
	for i := len(args); i < len(upgraded); i++ {
		key := upgraded[i]
		if !strings.HasPrefix(key, "--fingerprinting-") {
			continue
		}
		for _, raw := range m.Config.Browser.DefaultFingerprintArgs {
			arg := strings.TrimSpace(raw)
			name, _, _ := strings.Cut(arg, "=")
			if strings.EqualFold(name, key) {
				upgraded[i] = arg
			}
		}
	}
	return upgraded
}

func upgradeLegacyMinimalFingerprintArgs(args []string) []string {
	if !isLegacyMinimalFingerprintArgs(args) {
		return append([]string{}, args...)
	}
	out := append([]string{}, args...)
	for _, defaultArg := range effectiveRuntimeFingerprintArgs {
		if !fingerprintArgContains(out, defaultArg) {
			out = append(out, defaultArg)
		}
	}
	return out
}

func isLegacyMinimalFingerprintArgs(args []string) bool {
	if len(args) != 2 {
		return false
	}
	hasBrand := false
	hasPlatform := false
	for _, arg := range args {
		trimmed := strings.TrimSpace(arg)
		if strings.HasPrefix(trimmed, "--fingerprint-brand=") {
			hasBrand = true
		}
		if strings.HasPrefix(trimmed, "--fingerprint-platform=") {
			hasPlatform = true
		}
	}
	return hasBrand && hasPlatform
}

func fingerprintArgContains(args []string, expected string) bool {
	for _, arg := range args {
		if strings.TrimSpace(arg) == expected {
			return true
		}
	}
	return false
}
