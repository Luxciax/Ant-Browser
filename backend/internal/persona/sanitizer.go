package persona

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"unicode"
)

type screenCandidate struct {
	Width       int
	Height      int
	AvailWidth  int
	AvailHeight int
	ScaleFactor float64
}

var windowsDesktopScreenPool = []screenCandidate{
	{Width: 1920, Height: 1080, AvailWidth: 1920, AvailHeight: 1040, ScaleFactor: 1.0},
	{Width: 1920, Height: 1080, AvailWidth: 1920, AvailHeight: 1032, ScaleFactor: 1.0},
	{Width: 2560, Height: 1440, AvailWidth: 2560, AvailHeight: 1400, ScaleFactor: 1.0},
	{Width: 1366, Height: 768, AvailWidth: 1366, AvailHeight: 728, ScaleFactor: 1.0},
	{Width: 1536, Height: 864, AvailWidth: 1536, AvailHeight: 824, ScaleFactor: 1.25},
	{Width: 1600, Height: 900, AvailWidth: 1600, AvailHeight: 860, ScaleFactor: 1.0},
	{Width: 1440, Height: 900, AvailWidth: 1440, AvailHeight: 860, ScaleFactor: 1.0},
	{Width: 1920, Height: 1200, AvailWidth: 1920, AvailHeight: 1160, ScaleFactor: 1.0},
	{Width: 1680, Height: 1050, AvailWidth: 1680, AvailHeight: 1010, ScaleFactor: 1.0},
}

// Core Windows 10/11 desktop fonts present on standard installations.
var windowsCoreFonts = []string{
	"Arial", "Arial Black", "Bahnschrift", "Calibri", "Calibri Light",
	"Cambria", "Cambria Math", "Candara", "Comic Sans MS", "Consolas",
	"Constantia", "Corbel", "Courier New", "Ebrima", "Franklin Gothic Medium",
	"Gabriola", "Gadugi", "Georgia", "HoloLens MDL2 Assets", "Impact",
	"Ink Free", "Javanese Text", "Leelawadee UI", "Lucida Console", "Lucida Sans Unicode",
	"Malgun Gothic", "Marlett", "Microsoft Himalaya", "Microsoft JhengHei", "Microsoft JhengHei UI",
	"Microsoft New Tai Lue", "Microsoft PhagsPa", "Microsoft Sans Serif", "Microsoft Tai Le", "Microsoft YaHei",
	"Microsoft YaHei UI", "Microsoft Yi Baiti", "MingLiU-ExtB", "Mongolian Baiti", "MS Gothic",
	"MV Boli", "Myanmar Text", "Nirmala UI", "Palatino Linotype", "Segoe MDL2 Assets",
	"Segoe Print", "Segoe Script", "Segoe UI", "Segoe UI Historic", "Segoe UI Symbol",
	"SimSun", "Sitka Text", "Sylfaen", "Symbol", "Tahoma",
	"Times New Roman", "Trebuchet MS", "Verdana", "Webdings", "Wingdings",
	"Yu Gothic", "Yu Gothic UI",
}

// Optional common Windows desktop / Office fonts sampled deterministically per template ID.
var windowsOptionalFonts = []string{
	"Agency FB", "Algerian", "Arial Narrow", "Arial Rounded MT Bold", "Baskerville Old Face",
	"Bauhaus 93", "Bell MT", "Berlin Sans FB", "Bernard MT Condensed", "Book Antiqua",
	"Bookman Old Style", "Bradley Hand ITC", "Britannic Bold", "Broadway", "Brush Script MT",
	"Californian FB", "Calisto MT", "Castellar", "Centaur", "Century",
	"Century Gothic", "Century Schoolbook", "Chiller", "Colonna MT", "Cooper Black",
	"Copperplate Gothic Bold", "Copperplate Gothic Light", "Curlz MT", "Edwardian Script ITC", "Elephant",
	"Engravers MT", "Eras Bold ITC", "Eras Demi ITC", "Eras Light ITC", "Eras Medium ITC",
	"Felix Titling", "Footlight MT Light", "Forte", "Freestyle Script", "French Script MT",
	"Garamond", "Gigi", "Gill Sans MT", "Gloucester MT Extra Condensed", "Goudy Old Style",
	"Haettenschweiler", "Harlow Solid Italic", "Harrington", "High Tower Text", "Imprint MT Shadow",
	"Informal Roman", "Jokerman", "Juice ITC", "Kristen ITC", "Kunstler Script",
	"Lucida Bright", "Lucida Calligraphy", "Lucida Fax", "Lucida Handwriting", "Lucida Sans",
	"Magneto", "Maiandra GD", "Matura MT Script Capitals", "Mistral", "Modern No. 20",
	"Monotype Corsiva", "Niagara Engraved", "Niagara Solid", "OCR A Extended", "Old English Text MT",
	"Onyx", "Palace Script MT", "Parchment", "Perpetua", "Playbill",
	"Poor Richard", "Pristina", "Rage Italic", "Ravie", "Rockwell",
	"Script MT Bold", "Showcard Gothic", "Snap ITC", "Stencil", "Tempus Sans ITC",
	"Tw Cen MT", "Viner Hand ITC", "Vivaldi", "Vladimir Script", "Wide Latin",
	"Wingdings 2", "Wingdings 3",
}

// Disallowed font substrings/prefixes for Windows templates (macOS/Apple/Linux-exclusive fonts).
var disallowedWindowsFontPrefixes = []string{
	"apple",
	"bodoni 72",
	"sf pro",
	"sf compact",
	"sf mono",
	"sf ui",
	"helvetica neue",
	"geneva",
	"monaco",
	"menlo",
	"lucida grande",
	"avenir",
	"chalkboard",
	"chalkduster",
	"didot",
	"futura",
	"hoefler",
	"marker felt",
	"noteworthy",
	"optima",
	"papyrus",
	"skia",
	"zapfino",
	"pingfang",
	"hiragino",
	"heiti sc",
	"heiti tc",
	"songti sc",
	"songti tc",
	"kaiti sc",
	"kaiti tc",
	"baoli sc",
	"libian sc",
	"yuanti sc",
	"stheit",
	"stsong",
	"stkaiti",
	"stfangsong",
	"bpg ",
	"dejavu",
	"liberation",
	"ubuntu",
	"cantarell",
	"droid sans",
	"noto sans cjk",
	"noto serif cjk",
	"bitstream vera",
	"nimbus ",
	"urw ",
	"free sans",
	"freesans",
	"freeserif",
	"freemono",
	"charter",
	"cochin",
	"iowan old style",
	"marion",
	"new york",
	"phosphate",
	"savoye let",
	"signpainter",
	"snell roundhand",
	"superclarendon",
	"thonburi",
	"trattatello",
}

// Exact names that collide with Windows variants if matched purely by prefix (e.g. "Gill Sans" vs "Gill Sans MT").
var disallowedWindowsFontExact = map[string]bool{
	"gill sans":         true,
	"gill sans bold":    true,
	"gill sans light":   true,
	"gill sans semibold": true,
	"helvetica":         true,
	"times":             true,
	"courier":           true,
	"american typewriter": true,
	"baskerville":       true,
	"big caslon":        true,
	"copperplate":       true,
	"herculanum":        true,
	"luminari":          true,
}

func IsDisallowedWindowsFont(name string) bool {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		return false
	}
	if disallowedWindowsFontExact[s] {
		return true
	}
	for _, prefix := range disallowedWindowsFontPrefixes {
		if strings.HasPrefix(s, prefix) || (len(prefix) >= 5 && strings.Contains(s, prefix)) {
			// Preserve legitimate Windows "Copperplate Gothic *" / "Gill Sans MT*"
			if strings.HasPrefix(s, "copperplate gothic") || strings.HasPrefix(s, "gill sans mt") {
				return false
			}
			return true
		}
	}
	return false
}

func Sanitize(p Persona, opts SanitizeOptions) (Persona, SanitizeReport) {
	out := clonePersona(p)
	report := SanitizeReport{
		Notes: make([]string, 0),
	}

	out.TemplateID = strings.TrimSpace(out.TemplateID)
	out.OS.Family = normalizeOSFamily(out.OS.Family)

	if opts.TrimWhitespace {
		out.SampleID = strings.TrimSpace(out.SampleID)
		out.Source.Product = strings.TrimSpace(out.Source.Product)
		out.Source.DeviceType = strings.TrimSpace(out.Source.DeviceType)
		out.OS.Version = strings.TrimSpace(out.OS.Version)
		out.OS.Arch = strings.TrimSpace(out.OS.Arch)
		out.OS.Platform = strings.TrimSpace(out.OS.Platform)
		out.Identity.Brand = strings.TrimSpace(out.Identity.Brand)
		out.Identity.UserAgent = strings.TrimSpace(out.Identity.UserAgent)
		out.Browser.Product = strings.TrimSpace(out.Browser.Product)
		out.Browser.Family = strings.TrimSpace(out.Browser.Family)
		out.Browser.Version = strings.TrimSpace(out.Browser.Version)
		out.I18n.Language = strings.TrimSpace(out.I18n.Language)
		out.I18n.Timezone = strings.TrimSpace(out.I18n.Timezone)
		out.GPU.Vendor = strings.TrimSpace(out.GPU.Vendor)
		out.GPU.Renderer = strings.TrimSpace(out.GPU.Renderer)
		for i := range out.I18n.Languages {
			out.I18n.Languages[i] = strings.TrimSpace(out.I18n.Languages[i])
		}
	}

	// 1. Clean font list: deduplicate, drop empty, and strip macOS/Apple/Linux fonts for Windows profiles.
	if out.Fonts.List != nil {
		cleaned := make([]string, 0, len(out.Fonts.List))
		seen := make(map[string]struct{}, len(out.Fonts.List))
		for _, font := range out.Fonts.List {
			font = strings.TrimSpace(font)
			if font == "" {
				report.EmptyFontsRemoved++
				continue
			}
			if out.OS.Family == "windows" && IsDisallowedWindowsFont(font) {
				report.AppleFontsRemoved++
				continue
			}
			key := strings.ToLower(font)
			if _, exists := seen[key]; exists {
				report.DuplicateFontsRemoved++
				continue
			}
			seen[key] = struct{}{}
			cleaned = append(cleaned, font)
		}
		out.Fonts.List = cleaned
		out.Fonts.Count = len(cleaned)
	}
	if report.AppleFontsRemoved > 0 {
		report.Notes = append(report.Notes, fmt.Sprintf("移除 %d 个跨系统/Apple 污染字体", report.AppleFontsRemoved))
	}
	if report.DuplicateFontsRemoved > 0 {
		report.Notes = append(report.Notes, fmt.Sprintf("移除 %d 个重复字体条目", report.DuplicateFontsRemoved))
	}
	if report.EmptyFontsRemoved > 0 {
		report.Notes = append(report.Notes, fmt.Sprintf("移除 %d 个空字体条目", report.EmptyFontsRemoved))
	}

	// 2. Synthesize OS-compliant Windows font list for templates missing fonts (e.g. MoreLogin M1/M2).
	if out.OS.Family == "windows" && len(out.Fonts.List) == 0 {
		out.Fonts.List = synthesizeWindowsFonts(firstNonEmpty(out.TemplateID, out.SampleID, out.SourceFile))
		out.Fonts.Count = len(out.Fonts.List)
		if out.Fonts.Mode == "" {
			out.Fonts.Mode = "windows_synthesized"
		}
		report.FontsSynthesized = true
		report.Notes = append(report.Notes, fmt.Sprintf("已确定性合成 %d 个合规 Windows 桌面字体", out.Fonts.Count))
	}

	// 3. Remap MoreLogin host screen capture leak (1707x960 @ DPR=1.5 across all 105 samples).
	if isMoreLoginHostScreenLeak(out) {
		cand := pickWindowsScreenCandidate(firstNonEmpty(out.TemplateID, out.SampleID, out.SourceFile))
		out.Screen.Width = cand.Width
		out.Screen.Height = cand.Height
		out.Screen.AvailWidth = cand.AvailWidth
		out.Screen.AvailHeight = cand.AvailHeight
		out.Screen.ScaleFactor = cand.ScaleFactor
		if out.Screen.ColorDepth <= 0 {
			out.Screen.ColorDepth = 24
		}
		if out.Screen.PixelDepth <= 0 {
			out.Screen.PixelDepth = 24
		}
		report.HostScreenRemapped = true
		report.Notes = append(report.Notes, fmt.Sprintf("已修复宿主采集屏显泄漏 1707x960@1.5 → %dx%d@%g", cand.Width, cand.Height, cand.ScaleFactor))
	}

	// 4. General screen geometry normalization.
	screen := &out.Screen
	if screen.Width > 0 && (screen.AvailWidth <= 0 || screen.AvailWidth > screen.Width) {
		screen.AvailWidth = screen.Width
		report.ScreenGeometryFixed = true
	}
	if screen.Height > 40 && (screen.AvailHeight <= 0 || screen.AvailHeight >= screen.Height) {
		screen.AvailHeight = screen.Height - 40
		report.ScreenGeometryFixed = true
	}
	if screen.ColorDepth <= 0 {
		screen.ColorDepth = 24
	}
	if screen.PixelDepth <= 0 {
		screen.PixelDepth = screen.ColorDepth
	}
	if screen.ScaleFactor <= 0 || math.IsNaN(screen.ScaleFactor) || math.IsInf(screen.ScaleFactor, 0) {
		screen.ScaleFactor = 1.0
		report.ScreenGeometryFixed = true
	}
	if report.ScreenGeometryFixed {
		report.Notes = append(report.Notes, "已规范化屏幕可用区域与缩放几何字段")
	}

	// 5. Kernel version alignment metadata.
	if opts.CoreMajor > 0 && !opts.LockTemplateVersion {
		report.VersionAligned = true
		if out.Browser.Major > 0 && out.Browser.Major != opts.CoreMajor {
			report.Notes = append(report.Notes, fmt.Sprintf("编译时将主版本 %d 自动对齐当前内核主版本 %d", out.Browser.Major, opts.CoreMajor))
		}
	}

	out.GPU.VendorFamily = ClassifyGPUVendor(out.GPU.Vendor, out.GPU.Renderer)
	classifyPool(&out)
	out.CoreSignature = ComputeCoreSignature(out)

	return out, report
}

func isMoreLoginHostScreenLeak(p Persona) bool {
	if !strings.EqualFold(strings.TrimSpace(p.Source.Product), "morelogin") &&
		p.Format != FormatM1 && p.Format != FormatM2 {
		return false
	}
	return p.Screen.Width == 1707 && p.Screen.Height == 960 && math.Abs(p.Screen.ScaleFactor-1.5) < 0.01
}

func pickWindowsScreenCandidate(seedKey string) screenCandidate {
	sum := sha256.Sum256([]byte("ant-win-screen:" + seedKey))
	idx := binary.BigEndian.Uint64(sum[:8]) % uint64(len(windowsDesktopScreenPool))
	return windowsDesktopScreenPool[idx]
}

func synthesizeWindowsFonts(seedKey string) []string {
	sum := sha256.Sum256([]byte("ant-win-fonts:" + seedKey))
	extraCount := 20 + int(sum[0]%16) // 20..35 extra common fonts => total 82..97 realistic fonts
	if extraCount > len(windowsOptionalFonts) {
		extraCount = len(windowsOptionalFonts)
	}

	// Deterministic Fisher-Yates shuffle over a copy of optional fonts.
	pool := slices.Clone(windowsOptionalFonts)
	state := binary.BigEndian.Uint64(sum[8:16])
	if state == 0 {
		state = 0x9e3779b97f4a7c15
	}
	for i := len(pool) - 1; i > 0; i-- {
		state ^= state << 13
		state ^= state >> 7
		state ^= state << 17
		j := int(state % uint64(i+1))
		pool[i], pool[j] = pool[j], pool[i]
	}

	out := make([]string, 0, len(windowsCoreFonts)+extraCount)
	out = append(out, windowsCoreFonts...)
	out = append(out, pool[:extraCount]...)
	slices.Sort(out)
	return out
}

func clonePersona(p Persona) Persona {
	out := p
	out.RawSeed = bytes.Clone(p.RawSeed)
	out.Source.CreatedEnv = clonePointer(p.Source.CreatedEnv)
	out.Identity.UACH.Brands = slices.Clone(p.Identity.UACH.Brands)
	out.Identity.UACH.FullVersionList = slices.Clone(p.Identity.UACH.FullVersionList)
	out.I18n.Languages = slices.Clone(p.I18n.Languages)
	out.I18n.TimezoneOffset = clonePointer(p.I18n.TimezoneOffset)
	out.Fonts.List = slices.Clone(p.Fonts.List)
	out.GPU.WebGPUAvailable = clonePointer(p.GPU.WebGPUAvailable)
	out.GPU.WebGL1 = cloneWebGLProfile(p.GPU.WebGL1)
	out.GPU.WebGL2 = cloneWebGLProfile(p.GPU.WebGL2)
	return out
}

func clonePointer[T any](value *T) *T {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

func cloneWebGLProfile(p WebGLProfile) WebGLProfile {
	out := p
	out.Available = clonePointer(p.Available)
	out.Parameters = maps.Clone(p.Parameters)
	out.Extensions = slices.Clone(p.Extensions)
	out.ShaderPrecision = maps.Clone(p.ShaderPrecision)
	return out
}

func ClassifyGPUVendor(vendor, renderer string) string {
	combined := strings.ToLower(strings.TrimSpace(vendor) + " " + strings.TrimSpace(renderer))
	switch {
	case strings.Contains(combined, "nvidia"),
		strings.Contains(combined, "geforce"),
		strings.Contains(combined, "quadro"),
		strings.Contains(combined, "tesla"):
		return "nvidia"
	case strings.Contains(combined, "advanced micro devices"),
		strings.Contains(combined, "radeon"),
		containsWord(combined, "amd"),
		containsWord(combined, "ati"):
		return "amd"
	case strings.Contains(combined, "intel"),
		strings.Contains(combined, "iris xe"):
		return "intel"
	case strings.Contains(combined, "apple"):
		return "apple"
	default:
		return "other"
	}
}

// ScoreGPUAffinity scores compatibility between the physical host GPU vendor and the template GPU vendor.
// Exact known vendor match => 100; unknown host/template => 50; cross-vendor mismatch => 10.
func ScoreGPUAffinity(hostVendor, tplVendor string) int {
	h := strings.ToLower(strings.TrimSpace(hostVendor))
	t := strings.ToLower(strings.TrimSpace(tplVendor))
	if h == "" || h == "other" || t == "" || t == "other" {
		return 50
	}
	if h == t {
		return 100
	}
	return 10
}

// NormalizeSeedUint32 maps any int64 seed or fallback ID deterministically into [1, 2147483647].
func NormalizeSeedUint32(seed int64, fallbackID string) int64 {
	const maxSeed = 2147483647
	if seed > 0 {
		v := seed % maxSeed
		if v == 0 {
			return 1
		}
		return v
	}
	if seed < 0 {
		v := (-seed) % maxSeed
		if v == 0 {
			return 1
		}
		return v
	}
	sum := sha256.Sum256([]byte("ant-seed:" + strings.TrimSpace(fallbackID)))
	v := int64(binary.BigEndian.Uint32(sum[:4])%uint32(maxSeed-1)) + 1
	return v
}

func containsWord(text, target string) bool {
	words := strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for _, word := range words {
		if word == target {
			return true
		}
	}
	return false
}
