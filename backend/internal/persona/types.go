package persona

import (
	"encoding/json"
	"strings"
)

const SchemaVersion = 1

type TemplateFormat string

const (
	FormatK1              TemplateFormat = "k1"
	FormatM1              TemplateFormat = "m1"
	FormatM2              TemplateFormat = "m2"
	FormatClearcoteNative TemplateFormat = "clearcote_native"
	FormatUnknown         TemplateFormat = "unknown"
)

type TemplatePool string

const (
	PoolP0WindowsChromium TemplatePool = "p0_windows_chromium"
	PoolP1CrossOSChromium TemplatePool = "p1_cross_os_chromium"
	PoolExcluded          TemplatePool = "excluded"
)

type Persona struct {
	SchemaVersion int            `json:"schema_version"`
	TemplateID    string         `json:"template_id"`
	SampleID      string         `json:"sample_id,omitempty"`
	Format        TemplateFormat `json:"format"`
	SourceFile    string         `json:"source_file,omitempty"`
	Source        SourceSpec     `json:"source"`
	OS            OSSpec         `json:"os"`
	Identity      IdentitySpec   `json:"identity"`
	Browser       BrowserSpec    `json:"browser"`
	Hardware      HardwareSpec   `json:"hardware"`
	Screen        ScreenSpec     `json:"screen"`
	I18n          I18nSpec       `json:"i18n"`
	Fonts         FontsSpec      `json:"fonts"`
	GPU           GPUSpec        `json:"gpu"`
	WebRTC        WebRTCSpec     `json:"webrtc"`
	Noise         NoiseSpec      `json:"noise"`
	Seed          int64          `json:"seed,omitempty"`
	RawSeed       json.RawMessage `json:"raw_seed,omitempty"`
	ProxyGeoSync  ProxyGeoSync   `json:"proxy_geo_sync"`

	Pool          TemplatePool `json:"pool"`
	ExcludeReason string       `json:"exclude_reason,omitempty"`
	CoreSignature string       `json:"core_signature,omitempty"`
}

type SourceSpec struct {
	Product            string `json:"product"`
	FingerprintID      string `json:"fingerprint_id,omitempty"`
	FingerprintVersion string `json:"fingerprint_version,omitempty"`
	HCSource           string `json:"hc_source,omitempty"`
	DeviceType         string `json:"device_type,omitempty"`
	ExtractedAt        string `json:"extracted_at,omitempty"`
	Day                string `json:"day,omitempty"`
	CreatedEnv         *bool  `json:"created_env,omitempty"`
	Confidence         string `json:"confidence,omitempty"`
	EvidenceGrade      string `json:"evidence_grade,omitempty"`
}

type OSSpec struct {
	Family   string `json:"family"`
	Version  string `json:"version,omitempty"`
	Arch     string `json:"arch,omitempty"`
	Platform string `json:"platform,omitempty"`
}

type IdentitySpec struct {
	Brand     string   `json:"brand,omitempty"`
	UserAgent string   `json:"user_agent,omitempty"`
	UACH      UACHSpec `json:"ua_ch"`
}

type UACHSpec struct {
	Platform        string      `json:"platform,omitempty"`
	PlatformVersion string      `json:"platformVersion,omitempty"`
	Architecture    string      `json:"architecture,omitempty"`
	Bitness         string      `json:"bitness,omitempty"`
	Mobile          bool        `json:"mobile"`
	Brands          []UACHBrand `json:"brands,omitempty"`
	FullVersionList []UACHBrand `json:"fullVersionList,omitempty"`
	UAFullVersion   string      `json:"uaFullVersion,omitempty"`
	Wow64           bool        `json:"wow64"`
	Model           string      `json:"model,omitempty"`
}

type UACHBrand struct {
	Brand   string `json:"brand"`
	Version string `json:"version"`
}

type BrowserSpec struct {
	Product string `json:"product,omitempty"`
	Family  string `json:"family,omitempty"`
	Major   int    `json:"major,omitempty"`
	Version string `json:"version,omitempty"`
}

type HardwareSpec struct {
	Concurrency    int     `json:"concurrency"`
	DeviceMemoryGB float64 `json:"device_memory_gb"`
}

type ScreenSpec struct {
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	AvailWidth  int     `json:"availWidth"`
	AvailHeight int     `json:"availHeight"`
	ColorDepth  int     `json:"colorDepth"`
	PixelDepth  int     `json:"pixelDepth"`
	ScaleFactor float64 `json:"scaleFactor"`
}

type I18nSpec struct {
	Language       string   `json:"language,omitempty"`
	Languages      []string `json:"languages,omitempty"`
	Timezone       string   `json:"timezone,omitempty"`
	TimezoneSource string   `json:"timezone_source,omitempty"`
	TimezoneOffset *int     `json:"timezoneOffset,omitempty"`
}

type FontsSpec struct {
	Mode  string   `json:"mode,omitempty"`
	List  []string `json:"list,omitempty"`
	Count int      `json:"count"`
}

type GPUSpec struct {
	Mode            string       `json:"mode,omitempty"`
	Vendor          string       `json:"vendor,omitempty"`
	Renderer        string       `json:"renderer,omitempty"`
	VendorFamily    string       `json:"vendor_family,omitempty"`
	WebGL1          WebGLProfile `json:"webgl1"`
	WebGL2          WebGLProfile `json:"webgl2"`
	WebGPUAvailable *bool        `json:"webgpu_available,omitempty"`
}

type WebGLProfile struct {
	Available              *bool              `json:"available,omitempty"`
	WebGL2                 bool               `json:"webgl2"`
	Vendor                 string             `json:"vendor,omitempty"`
	Renderer               string             `json:"renderer,omitempty"`
	UnmaskedVendor         string             `json:"unmaskedVendor,omitempty"`
	UnmaskedRenderer       string             `json:"unmaskedRenderer,omitempty"`
	Version                string             `json:"version,omitempty"`
	ShadingLanguageVersion string             `json:"shadingLanguageVersion,omitempty"`
	Parameters             map[string]float64 `json:"parameters,omitempty"`
	Extensions             []string           `json:"extensions,omitempty"`
	ExtensionCount         int                `json:"extensionCount,omitempty"`
	ShaderPrecision        map[string]float64 `json:"shaderPrecision,omitempty"`
}

type WebRTCSpec struct {
	Mode     string `json:"mode,omitempty"`
	PublicIP string `json:"public_ip,omitempty"`
}

type NoiseChannel struct {
	Enabled bool   `json:"enabled"`
	Mode    string `json:"mode,omitempty"`
}

type NoiseSpec struct {
	Canvas      NoiseChannel `json:"canvas"`
	ClientRects NoiseChannel `json:"client_rects"`
	Audio       NoiseChannel `json:"audio"`
	WebGL       NoiseChannel `json:"webgl"`
}

type ProxyGeoSync struct {
	Timezone    bool `json:"timezone"`
	Language    bool `json:"language"`
	Geolocation bool `json:"geolocation"`
	WebRTCIP    bool `json:"webrtc_ip"`
}

type StealthPreset string

const (
	PresetLegacyPassthrough   StealthPreset = "legacy_passthrough"
	PresetRegistrationStealth StealthPreset = "registration_stealth"
	PresetBalanced            StealthPreset = "balanced"
	PresetHighIsolation       StealthPreset = "high_isolation"
)

func NormalizeStealthPreset(raw string) StealthPreset {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(PresetLegacyPassthrough):
		return PresetLegacyPassthrough
	case string(PresetRegistrationStealth):
		return PresetRegistrationStealth
	case string(PresetBalanced):
		return PresetBalanced
	case string(PresetHighIsolation):
		return PresetHighIsolation
	default:
		return PresetBalanced
	}
}

type SanitizeOptions struct {
	TrimWhitespace      bool `json:"trim_whitespace"`
	CoreMajor           int  `json:"core_major"`
	LockTemplateVersion bool `json:"lock_template_version"`
}

type SanitizeReport struct {
	DuplicateFontsRemoved int      `json:"duplicate_fonts_removed"`
	EmptyFontsRemoved     int      `json:"empty_fonts_removed"`
	AppleFontsRemoved     int      `json:"apple_fonts_removed"`
	FontsSynthesized      bool     `json:"fonts_synthesized"`
	VersionAligned        bool     `json:"version_aligned"`
	HostScreenRemapped    bool     `json:"host_screen_remapped"`
	ScreenGeometryFixed   bool     `json:"screen_geometry_fixed"`
	Notes                 []string `json:"notes,omitempty"`
}

type CompileOptions struct {
	Preset              StealthPreset `json:"preset"`
	CoreMajor           int           `json:"core_major"`
	LockTemplateVersion bool          `json:"lock_template_version"`
	HostGPUVendor       string        `json:"host_gpu_vendor,omitempty"`
	PreserveHostGPU     bool          `json:"preserve_host_gpu,omitempty"`
	ForceTemplateGPU    bool          `json:"force_template_gpu,omitempty"`
	ForceSpoofScreen    bool          `json:"force_spoof_screen,omitempty"`
	SyncProxyTimezone   bool          `json:"sync_proxy_timezone,omitempty"`
	SyncProxyWebRTCIP   bool          `json:"sync_proxy_webrtc_ip,omitempty"`
	SyncProxyLocation   bool          `json:"sync_proxy_location,omitempty"`
	ProxyTimezone       string        `json:"proxy_timezone,omitempty"`
	ProxyExitIP         string        `json:"proxy_exit_ip,omitempty"`
	ProxyLocation       string        `json:"proxy_location,omitempty"`
	FallbackProfileID   string        `json:"fallback_profile_id,omitempty"`
}

type ClearcoteCompileResult struct {
	Preset         StealthPreset `json:"preset"`
	ProfileJSON    []byte        `json:"-"`
	EncodedPayload string        `json:"-"`
	EncodedLen     int           `json:"encoded_len"`
	Args           []string      `json:"args"`
	GPUAffinity    int           `json:"gpu_affinity"`
	GPUDisabled    bool          `json:"gpu_disabled"`
	ScreenOmitted  bool          `json:"screen_omitted"`
	TrimmedFields  []string      `json:"trimmed_fields,omitempty"`
	Warnings       []string      `json:"warnings,omitempty"`
}

type FPChromiumCompileResult struct {
	Preset         StealthPreset `json:"preset"`
	Args           []string      `json:"args"`
	AppliedFields  []string      `json:"applied_fields"`
	DegradedFields []string      `json:"degraded_fields"`
	Warnings       []string      `json:"warnings,omitempty"`
}

type ScanIssue struct {
	Path       string `json:"path"`
	TemplateID string `json:"template_id,omitempty"`
	Message    string `json:"message"`
}

type ValidateOptions struct {
	CoreMajor           int  `json:"core_major"`
	LockTemplateVersion bool `json:"lock_template_version"`
	ProxyConfigured     bool `json:"proxy_configured"`
	LegacyWarnOnly      bool `json:"legacy_warn_only"`
}

type ValidationError struct {
	Field   string `json:"field"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

type ValidationResult struct {
	OK       bool              `json:"ok"`
	Errors   []ValidationError `json:"errors"`
	Warnings []ValidationError `json:"warnings"`
}

func normalizeOSFamily(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))

	switch s {
	case "windows", "win", "win32", "win64":
		return "windows"
	case "macos", "mac os", "mac os x", "osx", "darwin", "macintel":
		return "macos"
	case "linux", "gnu/linux":
		return "linux"
	case "android":
		return "android"
	case "ios", "iphone", "ipad", "ipados":
		return "ios"
	default:
		return s
	}
}

func normalizeBrowserFamily(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))

	switch s {
	case "google chrome", "chrome":
		return "chrome"
	case "microsoft edge", "msedge", "edg", "edge":
		return "edge"
	case "chromium":
		return "chromium"
	case "opera", "opr":
		return "opera"
	case "vivaldi":
		return "vivaldi"
	case "firefox", "mozilla firefox":
		return "firefox"
	case "safari", "mobile safari":
		return "safari"
	default:
		return s
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if s := strings.TrimSpace(value); s != "" {
			return s
		}
	}
	return ""
}
