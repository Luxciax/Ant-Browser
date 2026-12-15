package persona

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

var (
	ErrUnknownTemplateFormat = errors.New("无法识别模板格式")
	ErrNativeProfile         = errors.New("检测到 Clearcote 原生 Profile")
	ErrMissingTemplateID      = errors.New("模板缺少 template_id")

	edgeVersionPattern = regexp.MustCompile(
		`(?i)\bEdg(?:A|iOS)?/([0-9]+)(?:\.[0-9]+)*`,
	)
	chromeVersionPattern = regexp.MustCompile(
		`(?i)\b(?:Chrome|Chromium|CriOS)/([0-9]+)(?:\.[0-9]+)*`,
	)
	firefoxVersionPattern = regexp.MustCompile(
		`(?i)\b(?:Firefox|FxiOS)/([0-9]+)(?:\.[0-9]+)*`,
	)
)

type k1Document struct {
	SchemaVersion int          `json:"schema_version"`
	TemplateID    string       `json:"template_id"`
	Source        SourceSpec   `json:"source"`
	OS            OSSpec       `json:"os"`
	Identity      IdentitySpec `json:"identity"`
	Browser       BrowserSpec  `json:"browser"`
	Hardware      HardwareSpec `json:"hardware"`
	Screen        ScreenSpec   `json:"screen"`
	I18n          I18nSpec     `json:"i18n"`
	Fonts         FontsSpec    `json:"fonts"`
	GPU           GPUSpec      `json:"gpu"`
	WebRTC        WebRTCSpec   `json:"webrtc"`
	Noise         NoiseSpec    `json:"noise"`
	Seed          int64        `json:"seed"`
	ProxyGeoSync  ProxyGeoSync `json:"proxy_geo_sync"`
}

type moreLoginDocument struct {
	SchemaVersion int             `json:"schema_version"`
	TemplateID    string          `json:"template_id"`
	SampleID      string          `json:"sample_id"`
	Source        string          `json:"source"`
	Day           string          `json:"day"`
	ExtractedAt   string          `json:"extracted_at"`
	Confidence    string          `json:"confidence"`
	EvidenceGrade string          `json:"evidence_grade"`
	CreatedEnv    *bool           `json:"created_env"`
	Seed          json.RawMessage `json:"seed"`
	Fixed         *moreLoginFixed `json:"fixed"`
}

type moreLoginFixed struct {
	OSFamily            string          `json:"os_family"`
	OSVersion           string          `json:"os_version"`
	BrowserFamily       string          `json:"browser_family"`
	Platform            string          `json:"platform"`
	UserAgent           string          `json:"userAgent"`
	UACH                UACHSpec        `json:"ua_ch"`
	Language            string          `json:"language"`
	Languages           []string        `json:"languages"`
	Timezone            string          `json:"timezone"`
	TimezoneOffset      *int            `json:"timezoneOffset"`
	HardwareConcurrency int             `json:"hardwareConcurrency"`
	DeviceMemory        float64         `json:"deviceMemory"`
	Screen              moreLoginScreen `json:"screen"`
	GPU                 moreLoginGPU    `json:"gpu"`
	Fonts               json.RawMessage `json:"fonts"`
}

type moreLoginScreen struct {
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	AvailWidth       int     `json:"availWidth"`
	AvailHeight      int     `json:"availHeight"`
	ColorDepth       int     `json:"colorDepth"`
	PixelDepth       int     `json:"pixelDepth"`
	DevicePixelRatio float64 `json:"devicePixelRatio"`
	ScaleFactor      float64 `json:"scaleFactor"`
}

type moreLoginGPU struct {
	WebGL1          json.RawMessage `json:"webgl1"`
	WebGL2          json.RawMessage `json:"webgl2"`
	RawProvider     string          `json:"raw_provider"`
	RawRender       string          `json:"raw_render"`
	WebGPUAvailable *bool           `json:"webgpu_available"`
}

func cleanJSON(raw []byte) []byte {
	raw = bytes.TrimSpace(raw)
	raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	return bytes.TrimSpace(raw)
}

func hasJSONValue(raw json.RawMessage) bool {
	raw = bytes.TrimSpace(raw)
	return len(raw) != 0 && !bytes.Equal(raw, []byte("null"))
}

func IsNativeClearcoteProfile(raw []byte) bool {
	var root map[string]json.RawMessage

	if err := json.Unmarshal(cleanJSON(raw), &root); err != nil {
		return false
	}

	return isNativeRoot(root)
}

func isNativeRoot(root map[string]json.RawMessage) bool {
	if root == nil {
		return false
	}

	_, hasID := root["template_id"]
	_, hasFixed := root["fixed"]
	_, hasOS := root["os"]

	if hasID && (hasFixed || hasOS) {
		return false
	}

	for _, key := range []string{
		"hardware_concurrency",
		"device_memory",
		"navigator",
		"webgl",
	} {
		if hasJSONValue(root[key]) {
			return true
		}
	}

	if raw, ok := root["fonts"]; ok {
		var fonts map[string]json.RawMessage
		if json.Unmarshal(raw, &fonts) == nil {
			if _, found := fonts["detected"]; found {
				return true
			}
		}
	}

	return false
}

func ParseTemplateBytes(raw []byte, fileName string) (Persona, error) {
	raw = cleanJSON(raw)

	if len(raw) == 0 {
		return Persona{}, errors.New("模板内容为空")
	}

	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return Persona{}, fmt.Errorf("解析 JSON 失败: %w", err)
	}

	if root == nil {
		return Persona{}, errors.New("模板顶层必须是 JSON 对象")
	}

	var p Persona
	var err error

	switch {
	case hasKey(root, "fixed"):
		format := FormatM1

		if hasKey(root, "day") || hasKey(root, "created_env") {
			format = FormatM2
		}

		p, err = parseMoreLogin(raw, format)

	case hasKey(root, "template_id") && hasKey(root, "os"):
		p, err = parseK1(raw)

	case isNativeRoot(root):
		return Persona{
			Format:     FormatClearcoteNative,
			SourceFile: fileName,
		}, ErrNativeProfile

	default:
		return Persona{}, ErrUnknownTemplateFormat
	}

	if err != nil {
		return Persona{}, err
	}

	p.TemplateID = strings.TrimSpace(p.TemplateID)
	if p.TemplateID == "" {
		return Persona{}, ErrMissingTemplateID
	}

	if p.SchemaVersion == 0 {
		p.SchemaVersion = SchemaVersion
	}

	if p.SchemaVersion != SchemaVersion {
		return Persona{}, fmt.Errorf(
			"不支持的 schema_version %d，当前支持 %d",
			p.SchemaVersion,
			SchemaVersion,
		)
	}

	p.SourceFile = fileName
	p.OS.Family = normalizeOSFamily(p.OS.Family)

	if p.Browser.Major <= 0 {
		p.Browser.Major = extractBrowserMajor(p.Identity.UserAgent)
	}

	if p.Browser.Major <= 0 {
		p.Browser.Major = majorFromVersion(p.Browser.Version)
	}

	if p.Browser.Major <= 0 {
		p.Browser.Major = majorFromVersion(p.Identity.UACH.UAFullVersion)
	}

	p.GPU.VendorFamily = ClassifyGPUVendor(
		p.GPU.Vendor,
		p.GPU.Renderer,
	)

	classifyPool(&p)
	p.CoreSignature = ComputeCoreSignature(p)

	return p, nil
}

func hasKey(root map[string]json.RawMessage, key string) bool {
	_, ok := root[key]
	return ok
}

func parseK1(raw []byte) (Persona, error) {
	var doc k1Document

	if err := json.Unmarshal(raw, &doc); err != nil {
		return Persona{}, fmt.Errorf("解析 K1 模板失败: %w", err)
	}

	p := Persona{
		SchemaVersion: doc.SchemaVersion,
		TemplateID:    doc.TemplateID,
		Format:        FormatK1,
		Source:        doc.Source,
		OS:            doc.OS,
		Identity:      doc.Identity,
		Browser:       doc.Browser,
		Hardware:      doc.Hardware,
		Screen:        doc.Screen,
		I18n:          doc.I18n,
		Fonts:         doc.Fonts,
		GPU:           doc.GPU,
		WebRTC:        doc.WebRTC,
		Noise:         doc.Noise,
		Seed:          doc.Seed,
		ProxyGeoSync:  doc.ProxyGeoSync,
	}

	p.Source.Product = firstNonEmpty(p.Source.Product, "kameleo")

	if p.Browser.Product == "" {
		p.Browser.Product = normalizeBrowserFamily(p.Identity.Brand)
	}

	if p.Identity.Brand == "" {
		p.Identity.Brand = displayBrowserBrand(p.Browser.Product)
	}

	if p.Browser.Version == "" {
		p.Browser.Version = p.Identity.UACH.UAFullVersion
	}

	return p, nil
}

func parseMoreLogin(
	raw []byte,
	format TemplateFormat,
) (Persona, error) {
	var doc moreLoginDocument

	if err := json.Unmarshal(raw, &doc); err != nil {
		return Persona{}, fmt.Errorf("解析 MoreLogin 模板失败: %w", err)
	}

	if doc.Fixed == nil {
		return Persona{}, errors.New("MoreLogin 模板缺少有效的 fixed 对象")
	}

	f := doc.Fixed

	webgl1, err := parseWebGL(f.GPU.WebGL1)
	if err != nil {
		return Persona{}, fmt.Errorf("解析 fixed.gpu.webgl1 失败: %w", err)
	}

	webgl2, err := parseWebGL(f.GPU.WebGL2)
	if err != nil {
		return Persona{}, fmt.Errorf("解析 fixed.gpu.webgl2 失败: %w", err)
	}

	fonts, err := parseFonts(f.Fonts)
	if err != nil {
		return Persona{}, fmt.Errorf("解析 fixed.fonts 失败: %w", err)
	}

	brand := inferBrowserBrand(f.BrowserFamily, f.UserAgent)
	scale := f.Screen.DevicePixelRatio

	if scale == 0 {
		scale = f.Screen.ScaleFactor
	}

	p := Persona{
		SchemaVersion: doc.SchemaVersion,
		TemplateID:    doc.TemplateID,
		SampleID:      doc.SampleID,
		Format:        format,
		RawSeed:       bytes.Clone(doc.Seed),

		Source: SourceSpec{
			Product:       firstNonEmpty(doc.Source, "morelogin"),
			Day:           doc.Day,
			CreatedEnv:    doc.CreatedEnv,
			ExtractedAt:   doc.ExtractedAt,
			Confidence:    doc.Confidence,
			EvidenceGrade: doc.EvidenceGrade,
		},

		OS: OSSpec{
			Family:   f.OSFamily,
			Version:  f.OSVersion,
			Arch:     f.UACH.Architecture,
			Platform: f.Platform,
		},

		Identity: IdentitySpec{
			Brand:     brand,
			UserAgent: f.UserAgent,
			UACH:      f.UACH,
		},

		Browser: BrowserSpec{
			Product: normalizeBrowserFamily(brand),
			Family:  normalizeBrowserFamily(f.BrowserFamily),
			Major:   extractBrowserMajor(f.UserAgent),
			Version: f.UACH.UAFullVersion,
		},

		Hardware: HardwareSpec{
			Concurrency:    f.HardwareConcurrency,
			DeviceMemoryGB: f.DeviceMemory,
		},

		Screen: ScreenSpec{
			Width:       f.Screen.Width,
			Height:      f.Screen.Height,
			AvailWidth:  f.Screen.AvailWidth,
			AvailHeight: f.Screen.AvailHeight,
			ColorDepth:  f.Screen.ColorDepth,
			PixelDepth:  f.Screen.PixelDepth,
			ScaleFactor: scale,
		},

		I18n: I18nSpec{
			Language:       f.Language,
			Languages:      f.Languages,
			Timezone:       f.Timezone,
			TimezoneOffset: f.TimezoneOffset,
		},

		Fonts: fonts,

		GPU: GPUSpec{
			Vendor: firstNonEmpty(
				f.GPU.RawProvider,
				webgl1.UnmaskedVendor,
				webgl2.UnmaskedVendor,
				webgl1.Vendor,
				webgl2.Vendor,
			),
			Renderer: firstNonEmpty(
				f.GPU.RawRender,
				webgl1.UnmaskedRenderer,
				webgl2.UnmaskedRenderer,
				webgl1.Renderer,
				webgl2.Renderer,
			),
			WebGL1:          webgl1,
			WebGL2:          webgl2,
			WebGPUAvailable: f.GPU.WebGPUAvailable,
		},
	}

	return p, nil
}

func parseFonts(raw json.RawMessage) (FontsSpec, error) {
	if !hasJSONValue(raw) {
		return FontsSpec{}, nil
	}

	raw = bytes.TrimSpace(raw)

	if raw[0] == '[' {
		var list []string

		if err := json.Unmarshal(raw, &list); err != nil {
			return FontsSpec{}, err
		}

		return FontsSpec{
			List:  list,
			Count: len(list),
		}, nil
	}

	var fonts struct {
		Mode     string   `json:"mode"`
		List     []string `json:"list"`
		Detected []string `json:"detected"`
		Count    int      `json:"count"`
	}

	if err := json.Unmarshal(raw, &fonts); err != nil {
		return FontsSpec{}, err
	}

	if fonts.List == nil {
		fonts.List = fonts.Detected
	}

	if fonts.Count == 0 {
		fonts.Count = len(fonts.List)
	}

	return FontsSpec{
		Mode:  fonts.Mode,
		List:  fonts.List,
		Count: fonts.Count,
	}, nil
}

func parseWebGL(raw json.RawMessage) (WebGLProfile, error) {
	if !hasJSONValue(raw) {
		return WebGLProfile{}, nil
	}

	var profile WebGLProfile
	if err := json.Unmarshal(raw, &profile); err != nil {
		return WebGLProfile{}, err
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return WebGLProfile{}, err
	}

	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	for _, key := range keys {
		switch key {
		case "available",
			"webgl2",
			"vendor",
			"renderer",
			"unmaskedVendor",
			"unmaskedRenderer",
			"version",
			"shadingLanguageVersion",
			"parameters",
			"extensions",
			"extensionCount",
			"shaderPrecision":
			continue
		}

		value := bytes.TrimSpace(fields[key])
		if len(value) == 0 {
			continue
		}

		if value[0] != '-' && (value[0] < '0' || value[0] > '9') {
			continue
		}

		var number float64
		if err := json.Unmarshal(value, &number); err != nil {
			return WebGLProfile{}, fmt.Errorf("%s: %w", key, err)
		}

		name := glParameterName(key)
		if name == "" {
			continue
		}

		if profile.Parameters == nil {
			profile.Parameters = make(map[string]float64)
		}

		if _, exists := profile.Parameters[name]; !exists {
			profile.Parameters[name] = number
		}
	}

	return profile, nil
}

func glParameterName(raw string) string {
	switch raw {
	case "maxTextureSize":
		return "MAX_TEXTURE_SIZE"
	case "maxRenderbufferSize":
		return "MAX_RENDERBUFFER_SIZE"
	case "maxVertexAttribs":
		return "MAX_VERTEX_ATTRIBS"
	case "maxCombinedTextureImageUnits":
		return "MAX_COMBINED_TEXTURE_IMAGE_UNITS"
	case "max3DTextureSize":
		return "MAX_3D_TEXTURE_SIZE"
	case "max2DTextureSize":
		return "MAX_2D_TEXTURE_SIZE"
	}

	runes := []rune(strings.TrimSpace(raw))

	var b strings.Builder
	separator := false

	for i, r := range runes {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			if b.Len() > 0 {
				separator = true
			}
			continue
		}

		if i > 0 && unicode.IsUpper(r) {
			prev := runes[i-1]

			if unicode.IsLower(prev) || unicode.IsDigit(prev) {
				separator = true
			} else if unicode.IsUpper(prev) &&
				i+1 < len(runes) &&
				unicode.IsLower(runes[i+1]) {
				separator = true
			}
		}

		if separator && b.Len() > 0 {
			b.WriteByte('_')
		}

		separator = false
		b.WriteRune(unicode.ToUpper(r))
	}

	return b.String()
}

func extractBrowserMajor(ua string) int {
	for _, pattern := range []*regexp.Regexp{
		edgeVersionPattern,
		chromeVersionPattern,
		firefoxVersionPattern,
	} {
		match := pattern.FindStringSubmatch(ua)

		if len(match) != 2 {
			continue
		}

		major, err := strconv.Atoi(match[1])
		if err == nil && major > 0 {
			return major
		}
	}

	return 0
}

func majorFromVersion(version string) int {
	version = strings.TrimSpace(version)
	majorText, _, _ := strings.Cut(version, ".")

	major, err := strconv.Atoi(majorText)
	if err != nil || major <= 0 {
		return 0
	}

	return major
}

func inferBrowserBrand(family, ua string) string {
	if edgeVersionPattern.MatchString(ua) {
		return "Edge"
	}

	if firefoxVersionPattern.MatchString(ua) {
		return "Firefox"
	}

	switch normalizeBrowserFamily(family) {
	case "edge":
		return "Edge"
	case "firefox":
		return "Firefox"
	case "opera":
		return "Opera"
	case "vivaldi":
		return "Vivaldi"
	case "safari":
		return "Safari"
	default:
		return "Chrome"
	}
}

func displayBrowserBrand(product string) string {
	switch normalizeBrowserFamily(product) {
	case "chrome":
		return "Chrome"
	case "chromium":
		return "Chromium"
	case "edge":
		return "Edge"
	case "firefox":
		return "Firefox"
	case "opera":
		return "Opera"
	case "vivaldi":
		return "Vivaldi"
	case "safari":
		return "Safari"
	default:
		return strings.TrimSpace(product)
	}
}

func ParseTemplateFile(path string) (Persona, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Persona{}, fmt.Errorf("读取模板 %q 失败: %w", path, err)
	}

	p, err := ParseTemplateBytes(raw, path)
	if err != nil {
		return p, fmt.Errorf("模板 %q: %w", path, err)
	}

	return p, nil
}

func ScanTemplateDirectory(dir string) ([]Persona, []ScanIssue, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, nil, errors.New("模板目录不能为空")
	}

	dir = filepath.Clean(dir)

	info, err := os.Stat(dir)
	if err != nil {
		return nil, nil, fmt.Errorf("读取模板目录失败: %w", err)
	}

	if !info.IsDir() {
		return nil, nil, fmt.Errorf("%q 不是目录", dir)
	}

	dirs, err := resolveTemplateDirectories(dir)
	if err != nil {
		return nil, nil, err
	}

	items := make([]Persona, 0)
	issues := make([]ScanIssue, 0)

	for _, current := range dirs {
		entries, err := os.ReadDir(current)
		if err != nil {
			return nil, nil, fmt.Errorf(
				"扫描目录 %q 失败: %w",
				current,
				err,
			)
		}

		for _, entry := range entries {
			if entry.IsDir() ||
				entry.Type()&os.ModeSymlink != 0 ||
				!entry.Type().IsRegular() {
				continue
			}

			name := entry.Name()
			if !strings.EqualFold(filepath.Ext(name), ".json") {
				continue
			}

			switch strings.ToLower(name) {
			case "index.json",
				"catalog.json",
				"stats.json",
				"personas.json":
				continue
			}

			path := filepath.Join(current, name)

			p, err := ParseTemplateFile(path)
			if err != nil {
				if errors.Is(err, ErrNativeProfile) {
					continue
				}

				issues = append(issues, ScanIssue{
					Path:       path,
					TemplateID: p.TemplateID,
					Message:    err.Error(),
				})
				continue
			}

			items = append(items, p)
		}
	}

	sortPersonas(items)

	sort.SliceStable(issues, func(i, j int) bool {
		return issues[i].Path < issues[j].Path
	})

	return items, issues, nil
}

func resolveTemplateDirectories(dir string) ([]string, error) {
	candidates := []string{
		filepath.Join(dir, "persona_templates", "templates"),
		filepath.Join(
			dir,
			"07_MoreLogin",
			"persona_templates",
			"templates",
		),
	}

	dirs := make([]string, 0, len(candidates))

	for _, candidate := range candidates {
		info, err := os.Stat(candidate)

		if errors.Is(err, os.ErrNotExist) {
			continue
		}

		if err != nil {
			return nil, fmt.Errorf(
				"检查模板子目录 %q 失败: %w",
				candidate,
				err,
			)
		}

		if info.IsDir() {
			dirs = append(dirs, candidate)
		}
	}

	if len(dirs) == 0 {
		return []string{dir}, nil
	}

	return dirs, nil
}

func classifyPool(p *Persona) {
	p.Pool = PoolExcluded
	p.ExcludeReason = ""

	osFamily := normalizeOSFamily(p.OS.Family)

	product := normalizeBrowserFamily(firstNonEmpty(
		p.Browser.Product,
		p.Identity.Brand,
		p.Browser.Family,
	))

	switch product {
	case "chrome", "edge", "chromium", "opera", "vivaldi":
	default:
		if product == "" {
			p.ExcludeReason = "缺少浏览器家族信息"
		} else {
			p.ExcludeReason = fmt.Sprintf(
				"浏览器 %s 不属于支持的 Chromium 家族",
				product,
			)
		}
		return
	}

	if isSoftwareGPURenderer(p.GPU.Renderer) {
		p.ExcludeReason = "软件渲染 GPU（SwiftShader/llvmpipe/Basic Render Driver）易触发风控，已排除"
		return
	}

	switch osFamily {
	case "windows":
		p.Pool = PoolP0WindowsChromium
	case "macos", "linux":
		p.Pool = PoolP1CrossOSChromium
	case "android", "ios":
		p.ExcludeReason = fmt.Sprintf(
			"移动操作系统 %s 不属于桌面模板范围",
			osFamily,
		)
	case "":
		p.ExcludeReason = "缺少操作系统家族信息"
	default:
		p.ExcludeReason = fmt.Sprintf(
			"暂不支持操作系统 %s",
			osFamily,
		)
	}
}

func isSoftwareGPURenderer(renderer string) bool {
	lower := strings.ToLower(strings.TrimSpace(renderer))
	if lower == "" {
		return false
	}
	return strings.Contains(lower, "swiftshader") ||
		strings.Contains(lower, "llvmpipe") ||
		strings.Contains(lower, "basic render driver") ||
		strings.Contains(lower, "software adapter")
}

func sortPersonas(items []Persona) {
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]

		if a.TemplateID != b.TemplateID {
			return a.TemplateID < b.TemplateID
		}

		if a.SourceFile != b.SourceFile {
			return a.SourceFile < b.SourceFile
		}

		return a.CoreSignature < b.CoreSignature
	})
}

func ComputeCoreSignature(p Persona) string {
	core := struct {
		OS       OSSpec       `json:"os"`
		Identity IdentitySpec `json:"identity"`
		Browser  BrowserSpec  `json:"browser"`
		Hardware HardwareSpec `json:"hardware"`
		Screen   ScreenSpec   `json:"screen"`
		I18n     I18nSpec     `json:"i18n"`
		Fonts    []string     `json:"fonts"`
		GPU      GPUSpec      `json:"gpu"`
	}{
		OS:       p.OS,
		Identity: p.Identity,
		Browser:  p.Browser,
		Hardware: p.Hardware,
		Screen:   p.Screen,
		I18n:     p.I18n,
		Fonts:    canonicalStringSet(p.Fonts.List),
		GPU:      p.GPU,
	}

	core.OS.Family = normalizeOSFamily(core.OS.Family)
	core.Browser.Product = normalizeBrowserFamily(core.Browser.Product)
	core.Browser.Family = normalizeBrowserFamily(core.Browser.Family)

	core.GPU.VendorFamily = ""
	core.GPU.Mode = ""

	core.GPU.WebGL1.Extensions = canonicalStringSet(
		core.GPU.WebGL1.Extensions,
	)
	core.GPU.WebGL2.Extensions = canonicalStringSet(
		core.GPU.WebGL2.Extensions,
	)

	core.GPU.WebGL1.ExtensionCount = len(core.GPU.WebGL1.Extensions)
	core.GPU.WebGL2.ExtensionCount = len(core.GPU.WebGL2.Extensions)

	data, err := json.Marshal(core)
	if err != nil {
		return ""
	}

	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func canonicalStringSet(values []string) []string {
	seen := make(map[string]struct{}, len(values))

	for _, value := range values {
		value = strings.TrimSpace(value)

		if value == "" {
			continue
		}

		seen[value] = struct{}{}
	}

	result := make([]string, 0, len(seen))

	for value := range seen {
		result = append(result, value)
	}

	sort.Strings(result)
	return result
}

func DeduplicatePersonas(
	items []Persona,
) (unique []Persona, duplicateGroups map[string][]string) {
	ordered := append([]Persona(nil), items...)

	for i := range ordered {
		ordered[i].CoreSignature = ComputeCoreSignature(ordered[i])
	}

	sortPersonas(ordered)

	unique = make([]Persona, 0, len(ordered))
	duplicateGroups = make(map[string][]string)

	first := make(map[string]string, len(ordered))

	for _, item := range ordered {
		signature := item.CoreSignature

		if signature == "" {
			unique = append(unique, item)
			continue
		}

		firstID, exists := first[signature]
		if !exists {
			first[signature] = item.TemplateID
			unique = append(unique, item)
			continue
		}

		if _, initialized := duplicateGroups[signature]; !initialized {
			duplicateGroups[signature] = []string{firstID}
		}

		duplicateGroups[signature] = append(
			duplicateGroups[signature],
			item.TemplateID,
		)
	}

	return unique, duplicateGroups
}
