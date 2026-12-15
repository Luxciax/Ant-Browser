package backend

import (
	"ant-chrome/backend/internal/browser"
	"ant-chrome/backend/internal/config"
	"ant-chrome/backend/internal/persona"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

type FingerprintTemplateFilter = browser.FingerprintTemplateFilter
type FingerprintTemplateStats = browser.FingerprintTemplateStats

type FingerprintTemplateImportSummary struct {
	Directory           string              `json:"directory"`
	TotalScanned        int                 `json:"totalScanned"`
	P0Imported          int                 `json:"p0Imported"`
	P1Imported          int                 `json:"p1Imported"`
	ExcludedCount       int                 `json:"excludedCount"`
	UniqueP0Count       int                 `json:"uniqueP0Count"`
	AppleFontsRemoved   int                 `json:"appleFontsRemoved"`
	FontsSynthesized    int                 `json:"fontsSynthesized"`
	HostScreensRemapped int                 `json:"hostScreensRemapped"`
	VersionsAligned     int                 `json:"versionsAligned"`
	Issues              []persona.ScanIssue `json:"issues,omitempty"`
}

type FingerprintTemplateListResult struct {
	Items         []browser.FingerprintTemplateRecord `json:"items"`
	Total         int                                 `json:"total"`
	HostGPUVendor string                              `json:"hostGpuVendor"`
	HostGPUNames  []string                            `json:"hostGpuNames,omitempty"`
}

type ProfilePersonaBindingView struct {
	ProfileID           string               `json:"profileId"`
	IsLegacy            bool                 `json:"isLegacy"`
	TemplateID          string               `json:"templateId,omitempty"`
	Preset              string               `json:"preset"`
	CompiledProfilePath string               `json:"compiledProfilePath,omitempty"`
	ProxyGeoSync        persona.ProxyGeoSync `json:"proxyGeoSync"`
	LockTemplateVersion bool                 `json:"lockTemplateVersion"`
	PreserveHostGPU     bool                 `json:"preserveHostGpu"`
	UpdatedAt           string               `json:"updatedAt,omitempty"`
}

type ApplyFingerprintTemplateRequest struct {
	ProfileID           string               `json:"profileId"`
	TemplateID          string               `json:"templateId"`
	Preset              string               `json:"preset"`
	ProxyGeoSync        persona.ProxyGeoSync `json:"proxyGeoSync"`
	LockTemplateVersion bool                 `json:"lockTemplateVersion"`
	PreserveHostGPU     bool                 `json:"preserveHostGpu"`
	ForceTemplateGPU    bool                 `json:"forceTemplateGpu"`
	ForceSpoofScreen    bool                 `json:"forceSpoofScreen"`
}

type ApplyFingerprintTemplateResult struct {
	Profile        *BrowserProfile           `json:"profile"`
	Binding        ProfilePersonaBindingView `json:"binding"`
	Backend        config.FingerprintBackend `json:"backend"`
	EncodedLen     int                       `json:"encodedLen,omitempty"`
	AppliedFields  []string                  `json:"appliedFields,omitempty"`
	DegradedFields []string                  `json:"degradedFields,omitempty"`
	Warnings       []string                  `json:"warnings,omitempty"`
}

type AssignRandomTemplateRequest struct {
	ProfileID           string               `json:"profileId"`
	Pool                string               `json:"pool,omitempty"`
	OSFamily            string               `json:"osFamily,omitempty"`
	Preset              string               `json:"preset"`
	ProxyGeoSync        persona.ProxyGeoSync `json:"proxyGeoSync"`
	LockTemplateVersion bool                 `json:"lockTemplateVersion"`
	PreserveHostGPU     bool                 `json:"preserveHostGpu"`
}

// BrowserFingerprintTemplatePickAndImportDir opens a native folder picker and imports all templates.
func (a *App) BrowserFingerprintTemplatePickAndImportDir() (*FingerprintTemplateImportSummary, error) {
	if a.ctx == nil {
		return nil, fmt.Errorf("目录选择器未初始化")
	}
	dir, err := wailsruntime.OpenDirectoryDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: "选择本地指纹模板目录（支持 Kameleo K1 / MoreLogin M1 / M2）",
	})
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(dir) == "" {
		return nil, nil
	}
	return a.BrowserFingerprintTemplateImportDir(dir)
}

// BrowserFingerprintTemplateImportDir scans a local directory of K1/M1/M2 templates, cleans known
// cross-OS/host-screen/version anomalies, pre-compiles Clearcote Profile JSONs into managed storage,
// and upserts metadata into SQLite without modifying any original research files.
func (a *App) BrowserFingerprintTemplateImportDir(dirPath string) (*FingerprintTemplateImportSummary, error) {
	if a == nil || a.browserMgr == nil || a.browserMgr.FingerprintTemplateDAO == nil {
		return nil, fmt.Errorf("指纹模板数据库未初始化")
	}
	dirPath = strings.TrimSpace(dirPath)
	if dirPath == "" {
		return nil, fmt.Errorf("请指定模板目录路径")
	}

	rawItems, issues, err := persona.ScanTemplateDirectory(dirPath)
	if err != nil {
		return nil, fmt.Errorf("扫描模板目录失败: %w", err)
	}

	compiledDir := a.resolveAppPath(filepath.Join("data", "fingerprint-profiles", "compiled"))
	if err := os.MkdirAll(compiledDir, 0o700); err != nil {
		return nil, fmt.Errorf("创建编译缓存目录失败: %w", err)
	}

	coreMajor := a.defaultChromeMajorForTemplates()
	hostGPUVendor := detectHostGPUVendor()
	now := time.Now().UTC().Format(time.RFC3339Nano)

	summary := &FingerprintTemplateImportSummary{
		Directory:    dirPath,
		TotalScanned: len(rawItems),
		Issues:       issues,
	}

	records := make([]browser.FingerprintTemplateRecord, 0, len(rawItems))
	p0Clean := make([]persona.Persona, 0, len(rawItems))

	for _, rawP := range rawItems {
		clean, report := persona.Sanitize(rawP, persona.SanitizeOptions{
			TrimWhitespace: true,
			CoreMajor:      coreMajor,
		})
		summary.AppleFontsRemoved += report.AppleFontsRemoved
		if report.FontsSynthesized {
			summary.FontsSynthesized++
		}
		if report.HostScreenRemapped {
			summary.HostScreensRemapped++
		}
		if report.VersionAligned {
			summary.VersionsAligned++
		}

		compiledPath := ""
		switch clean.Pool {
		case persona.PoolP0WindowsChromium:
			summary.P0Imported++
			p0Clean = append(p0Clean, clean)
		case persona.PoolP1CrossOSChromium:
			summary.P1Imported++
		default:
			summary.ExcludedCount++
		}

		if clean.Pool != persona.PoolExcluded {
			cres, cerr := persona.CompileClearcote(clean, persona.CompileOptions{
				Preset:        persona.PresetBalanced,
				CoreMajor:     coreMajor,
				HostGPUVendor: hostGPUVendor,
			})
			if cerr == nil && len(cres.ProfileJSON) > 0 {
				target := filepath.Join(compiledDir, sanitizeTemplateFileName(clean.TemplateID)+".json")
				if writeErr := os.WriteFile(target, cres.ProfileJSON, 0o600); writeErr == nil {
					compiledPath = target
				}
			}
		}

		personaBytes, _ := json.Marshal(clean)
		reportBytes, _ := json.Marshal(report)

		records = append(records, browser.FingerprintTemplateRecord{
			TemplateID:          clean.TemplateID,
			SourceProduct:       clean.Source.Product,
			Format:              string(clean.Format),
			Pool:                string(clean.Pool),
			OSFamily:            clean.OS.Family,
			OSVersion:           clean.OS.Version,
			BrowserBrand:        clean.Identity.Brand,
			BrowserMajor:        clean.Browser.Major,
			CPUCores:            clean.Hardware.Concurrency,
			DeviceMemory:        clean.Hardware.DeviceMemoryGB,
			ScreenWidth:         clean.Screen.Width,
			ScreenHeight:        clean.Screen.Height,
			ScaleFactor:         clean.Screen.ScaleFactor,
			GPUVendor:           clean.GPU.Vendor,
			GPURenderer:         clean.GPU.Renderer,
			GPUVendorFamily:     clean.GPU.VendorFamily,
			FontsCount:          clean.Fonts.Count,
			CoreSignature:       clean.CoreSignature,
			ExcludeReason:       clean.ExcludeReason,
			CompiledProfilePath: compiledPath,
			PersonaJSON:         string(personaBytes),
			SanitizeReportJSON:  string(reportBytes),
			ImportedAt:          now,
			UpdatedAt:           now,
		})
	}

	uniqueP0, _ := persona.DeduplicatePersonas(p0Clean)
	summary.UniqueP0Count = len(uniqueP0)

	if _, err := a.browserMgr.FingerprintTemplateDAO.BulkUpsert(records); err != nil {
		return nil, fmt.Errorf("保存模板库记录失败: %w", err)
	}
	return summary, nil
}

func (a *App) BrowserFingerprintTemplateList(filter browser.FingerprintTemplateFilter) (*FingerprintTemplateListResult, error) {
	if a == nil || a.browserMgr == nil || a.browserMgr.FingerprintTemplateDAO == nil {
		return nil, fmt.Errorf("指纹模板数据库未初始化")
	}
	items, total, err := a.browserMgr.FingerprintTemplateDAO.List(filter)
	if err != nil {
		return nil, err
	}
	return &FingerprintTemplateListResult{
		Items:         items,
		Total:         total,
		HostGPUVendor: detectHostGPUVendor(),
		HostGPUNames:  detectHostGPUNames(),
	}, nil
}

func (a *App) BrowserFingerprintTemplateStats() (browser.FingerprintTemplateStats, error) {
	if a == nil || a.browserMgr == nil || a.browserMgr.FingerprintTemplateDAO == nil {
		return browser.FingerprintTemplateStats{}, fmt.Errorf("指纹模板数据库未初始化")
	}
	return a.browserMgr.FingerprintTemplateDAO.Stats()
}

func (a *App) BrowserFingerprintTemplateDelete(templateID string) error {
	if a == nil || a.browserMgr == nil || a.browserMgr.FingerprintTemplateDAO == nil {
		return fmt.Errorf("指纹模板数据库未初始化")
	}
	return a.browserMgr.FingerprintTemplateDAO.Delete(templateID)
}

func (a *App) BrowserFingerprintTemplateClearAll() error {
	if a == nil || a.browserMgr == nil || a.browserMgr.FingerprintTemplateDAO == nil {
		return fmt.Errorf("指纹模板数据库未初始化")
	}
	return a.browserMgr.FingerprintTemplateDAO.ClearAll()
}

func (a *App) BrowserProfileGetPersonaBinding(profileID string) (*ProfilePersonaBindingView, error) {
	profileID = strings.TrimSpace(profileID)
	if profileID == "" {
		return nil, fmt.Errorf("profile id is required")
	}
	if a == nil || a.browserMgr == nil || a.browserMgr.PersonaBindingDAO == nil {
		return &ProfilePersonaBindingView{
			ProfileID: profileID,
			IsLegacy:  true,
			Preset:    string(persona.PresetLegacyPassthrough),
		}, nil
	}
	binding, err := a.browserMgr.PersonaBindingDAO.Get(profileID)
	if errors.Is(err, sql.ErrNoRows) {
		return &ProfilePersonaBindingView{
			ProfileID: profileID,
			IsLegacy:  true,
			Preset:    string(persona.PresetLegacyPassthrough),
		}, nil
	}
	if err != nil {
		return nil, err
	}
	var geoSync persona.ProxyGeoSync
	_ = json.Unmarshal([]byte(binding.ProxyGeoSyncJSON), &geoSync)
	return &ProfilePersonaBindingView{
		ProfileID:           binding.ProfileID,
		IsLegacy:            binding.Preset == "" || binding.Preset == string(persona.PresetLegacyPassthrough),
		TemplateID:          binding.TemplateID,
		Preset:              binding.Preset,
		CompiledProfilePath: binding.CompiledProfilePath,
		ProxyGeoSync:        geoSync,
		LockTemplateVersion: binding.LockTemplateVersion,
		PreserveHostGPU:     binding.PreserveHostGPU,
		UpdatedAt:           binding.UpdatedAt,
	}, nil
}

func (a *App) BrowserProfileClearPersonaBinding(profileID string) error {
	if a == nil || a.browserMgr == nil || a.browserMgr.PersonaBindingDAO == nil {
		return nil
	}
	return a.browserMgr.PersonaBindingDAO.Delete(strings.TrimSpace(profileID))
}

func (a *App) BrowserProfileAssignRandomTemplate(req AssignRandomTemplateRequest) (*ApplyFingerprintTemplateResult, error) {
	if a == nil || a.browserMgr == nil || a.browserMgr.FingerprintTemplateDAO == nil {
		return nil, fmt.Errorf("指纹模板数据库未初始化")
	}
	pool := strings.TrimSpace(req.Pool)
	if pool == "" {
		pool = string(persona.PoolP0WindowsChromium)
	}
	osFamily := strings.TrimSpace(req.OSFamily)
	if osFamily == "" && pool == string(persona.PoolP0WindowsChromium) {
		osFamily = "windows"
	}
	picked, err := a.browserMgr.FingerprintTemplateDAO.PickUnused(pool, osFamily, detectHostGPUVendor())
	if err != nil {
		return nil, fmt.Errorf("未能找到可用指纹模板（请先导入本地模板库）: %w", err)
	}
	return a.BrowserProfileApplyFingerprintTemplate(ApplyFingerprintTemplateRequest{
		ProfileID:           req.ProfileID,
		TemplateID:          picked.TemplateID,
		Preset:              req.Preset,
		ProxyGeoSync:        req.ProxyGeoSync,
		LockTemplateVersion: req.LockTemplateVersion,
		PreserveHostGPU:     req.PreserveHostGPU,
	})
}

func (a *App) BrowserProfileApplyFingerprintTemplate(req ApplyFingerprintTemplateRequest) (*ApplyFingerprintTemplateResult, error) {
	if a == nil || a.browserMgr == nil || a.browserMgr.FingerprintTemplateDAO == nil || a.browserMgr.PersonaBindingDAO == nil {
		return nil, fmt.Errorf("指纹模板服务未初始化")
	}
	profileID := strings.TrimSpace(req.ProfileID)
	templateID := strings.TrimSpace(req.TemplateID)
	if profileID == "" || templateID == "" {
		return nil, fmt.Errorf("profileId 与 templateId 均不能为空")
	}

	rec, err := a.browserMgr.FingerprintTemplateDAO.Get(templateID)
	if err != nil {
		return nil, fmt.Errorf("未找到模板 %s: %w", templateID, err)
	}
	if rec.Pool == string(persona.PoolExcluded) {
		return nil, fmt.Errorf("模板 %s 属于排除池（%s），不支持直接应用", templateID, rec.ExcludeReason)
	}

	var p persona.Persona
	if err := json.Unmarshal([]byte(rec.PersonaJSON), &p); err != nil {
		return nil, fmt.Errorf("解析模板 Persona 数据失败: %w", err)
	}

	a.maintenanceMu.Lock()
	defer a.maintenanceMu.Unlock()
	unlockRuntimeOp := a.lockProfileRuntimeOperation(profileID)
	defer unlockRuntimeOp()

	a.browserMgr.InitData()
	a.browserMgr.Mutex.Lock()
	profile, exists := a.browserMgr.Profiles[profileID]
	if !exists || profile == nil {
		a.browserMgr.Mutex.Unlock()
		return nil, fmt.Errorf("实例不存在: %s", profileID)
	}
	if browser.ProfileRuntimeMutationBlocked(profile) {
		state := browser.NormalizeProfileRuntimeState(profile)
		a.browserMgr.Mutex.Unlock()
		return nil, fmt.Errorf("实例当前状态为 %s，请先停止实例后再应用指纹模板", state)
	}
	coreID := strings.TrimSpace(profile.CoreId)
	proxyID := strings.TrimSpace(profile.ProxyId)
	a.browserMgr.Mutex.Unlock()

	core, coreFound := a.resolveBrowserCoreForFingerprintReport(coreID)
	backend := core.FingerprintBackend.LegacyDefault()
	coreMajor := 150
	if coreFound {
		if m := parseChromeMajor(a.browserMgr.GetChromeVersion(core.CorePath)); m > 0 {
			coreMajor = m
		}
	}

	preset := persona.NormalizeStealthPreset(req.Preset)
	if preset == persona.PresetLegacyPassthrough {
		preset = persona.PresetBalanced
	}

	clean, _ := persona.Sanitize(p, persona.SanitizeOptions{
		TrimWhitespace:      true,
		CoreMajor:           coreMajor,
		LockTemplateVersion: req.LockTemplateVersion,
	})
	vres := persona.Validate(clean, persona.ValidateOptions{
		CoreMajor:           coreMajor,
		LockTemplateVersion: req.LockTemplateVersion,
		ProxyConfigured:     proxyID != "" && !strings.EqualFold(proxyID, "__direct__"),
	})
	if !vres.OK {
		return nil, fmt.Errorf("指纹一致性校验未通过：%s", vres.Errors[0].Message)
	}

	compileOpts := persona.CompileOptions{
		Preset:              preset,
		CoreMajor:           coreMajor,
		LockTemplateVersion: req.LockTemplateVersion,
		HostGPUVendor:       detectHostGPUVendor(),
		PreserveHostGPU:     req.PreserveHostGPU,
		ForceTemplateGPU:    req.ForceTemplateGPU,
		ForceSpoofScreen:    req.ForceSpoofScreen,
		SyncProxyTimezone:   req.ProxyGeoSync.Timezone,
		SyncProxyWebRTCIP:   req.ProxyGeoSync.WebRTCIP,
		SyncProxyLocation:   req.ProxyGeoSync.Geolocation,
		FallbackProfileID:   profileID,
	}

	var nextArgs []string
	var compiledPath string
	var encodedLen int
	var appliedFields []string
	var degradedFields []string
	var warnings []string

	if backend == config.FingerprintBackendClearcote {
		cres, cerr := persona.CompileClearcote(clean, compileOpts)
		if cerr != nil {
			return nil, fmt.Errorf("Clearcote 模板编译失败: %w", cerr)
		}
		compiledDir := a.resolveAppPath(filepath.Join("data", "fingerprint-profiles", "compiled"))
		if err := os.MkdirAll(compiledDir, 0o700); err != nil {
			return nil, fmt.Errorf("创建编译目录失败: %w", err)
		}
		compiledPath = filepath.Join(compiledDir, fmt.Sprintf("profile_%s.json", sanitizeTemplateFileName(profileID)))
		if err := os.WriteFile(compiledPath, cres.ProfileJSON, 0o600); err != nil {
			return nil, fmt.Errorf("写入编译后的设备档案失败: %w", err)
		}

		storedMeta := map[string]any{
			"mode":   "profile",
			"preset": string(preset),
			"fingerprintProfile": map[string]any{
				"source":   "file",
				"filePath": compiledPath,
			},
		}
		metaBytes, _ := json.Marshal(storedMeta)
		nextArgs = append([]string{clearcoteConfigArg + string(metaBytes)}, cres.Args...)
		encodedLen = cres.EncodedLen
		warnings = cres.Warnings
		appliedFields = []string{"profile_json", "hardware", "ua_ch", "fonts", "tls_profile", "storage_quota", "webrtc_policy"}
		if !cres.GPUDisabled {
			appliedFields = append(appliedFields, "webgl_gpu")
		}
		if !cres.ScreenOmitted {
			appliedFields = append(appliedFields, "screen_geometry")
		}
	} else {
		fpres := persona.CompileFingerprintChromium(clean, compileOpts)
		nextArgs = fpres.Args
		appliedFields = fpres.AppliedFields
		degradedFields = fpres.DegradedFields
		warnings = fpres.Warnings
	}

	geoSyncBytes, _ := json.Marshal(req.ProxyGeoSync)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	binding := browser.ProfilePersonaBinding{
		ProfileID:           profileID,
		TemplateID:          templateID,
		Preset:              string(preset),
		CompiledProfilePath: compiledPath,
		ProxyGeoSyncJSON:    string(geoSyncBytes),
		CustomOverridesJSON: "{}",
		LockTemplateVersion: req.LockTemplateVersion,
		PreserveHostGPU:     req.PreserveHostGPU,
		UpdatedAt:           now,
	}

	a.browserMgr.Mutex.Lock()
	previous := *profile
	profile.FingerprintArgs = nextArgs
	profile.UpdatedAt = now
	var saveErr error
	if a.browserMgr.ProfileDAO != nil {
		saveErr = a.browserMgr.ProfileDAO.Upsert(profile)
	} else {
		saveErr = a.browserMgr.SaveProfiles()
	}
	if saveErr != nil {
		*profile = previous
		a.browserMgr.Mutex.Unlock()
		return nil, fmt.Errorf("保存实例指纹参数失败: %w", saveErr)
	}
	if bindErr := a.browserMgr.PersonaBindingDAO.Upsert(binding); bindErr != nil {
		*profile = previous
		if a.browserMgr.ProfileDAO != nil {
			_ = a.browserMgr.ProfileDAO.Upsert(profile)
		} else {
			_ = a.browserMgr.SaveProfiles()
		}
		a.browserMgr.Mutex.Unlock()
		return nil, fmt.Errorf("保存实例模板绑定失败: %w", bindErr)
	}
	snapshot := copyBrowserProfileSnapshot(profile)
	a.browserMgr.Mutex.Unlock()

	return &ApplyFingerprintTemplateResult{
		Profile: snapshot,
		Binding: ProfilePersonaBindingView{
			ProfileID:           binding.ProfileID,
			IsLegacy:            false,
			TemplateID:          binding.TemplateID,
			Preset:              binding.Preset,
			CompiledProfilePath: binding.CompiledProfilePath,
			ProxyGeoSync:        req.ProxyGeoSync,
			LockTemplateVersion: binding.LockTemplateVersion,
			PreserveHostGPU:     binding.PreserveHostGPU,
			UpdatedAt:           binding.UpdatedAt,
		},
		Backend:        backend,
		EncodedLen:     encodedLen,
		AppliedFields:  appliedFields,
		DegradedFields: degradedFields,
		Warnings:       warnings,
	}, nil
}

// applyActivePersonaLaunchPolicy enforces launch-time Proxy-Geo Sync and Fail-Closed consistency checks
// ONLY for profiles that have an active non-legacy persona binding.
// Pre-existing/legacy profiles without a binding (or preset=legacy_passthrough) return fingerprintLaunchArgs
// 100% UNMODIFIED (byte-for-byte zero drift).
func (a *App) applyActivePersonaLaunchPolicy(
	profile *BrowserProfile,
	input browserStartInput,
	effectiveProxy string,
	fingerprintLaunchArgs []string,
) ([]string, error) {
	if a == nil || a.browserMgr == nil || a.browserMgr.PersonaBindingDAO == nil || profile == nil {
		return fingerprintLaunchArgs, nil
	}
	binding, err := a.browserMgr.PersonaBindingDAO.Get(profile.ProfileId)
	if errors.Is(err, sql.ErrNoRows) {
		// Legacy Freeze: unmodified existing profiles MUST experience zero fingerprint drift.
		return fingerprintLaunchArgs, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取实例 Persona 绑定失败: %w", err)
	}
	if binding.Preset == "" || binding.Preset == string(persona.PresetLegacyPassthrough) {
		return fingerprintLaunchArgs, nil
	}

	core, coreFound := a.resolveBrowserCoreForFingerprintReport(profile.CoreId)
	backend := core.FingerprintBackend.LegacyDefault()
	coreMajor := 0
	if coreFound {
		coreMajor = parseChromeMajor(a.browserMgr.GetChromeVersion(core.CorePath))
	}
	hasProxy := strings.TrimSpace(effectiveProxy) != "" && strings.TrimSpace(effectiveProxy) != "direct://"

	// Fail-Closed validation against bound template persona (new/bound profiles only).
	if binding.TemplateID != "" && a.browserMgr.FingerprintTemplateDAO != nil {
		if rec, recErr := a.browserMgr.FingerprintTemplateDAO.Get(binding.TemplateID); recErr == nil && rec.PersonaJSON != "" {
			var boundPersona persona.Persona
			if json.Unmarshal([]byte(rec.PersonaJSON), &boundPersona) == nil {
				vres := persona.Validate(boundPersona, persona.ValidateOptions{
					CoreMajor:           coreMajor,
					LockTemplateVersion: binding.LockTemplateVersion,
					ProxyConfigured:     hasProxy,
					LegacyWarnOnly:      false,
				})
				if !vres.OK {
					return nil, fmt.Errorf("指纹一致性检查未通过：%s", vres.Errors[0].Message)
				}
			}
		}
	}

	var geoSync persona.ProxyGeoSync
	_ = json.Unmarshal([]byte(binding.ProxyGeoSyncJSON), &geoSync)

	out := append([]string{}, fingerprintLaunchArgs...)
	if hasProxy && (geoSync.Timezone || geoSync.WebRTCIP || geoSync.Geolocation) {
		proxyID := strings.TrimSpace(input.TemporaryProxyID)
		if proxyID == "" {
			proxyID = strings.TrimSpace(profile.ProxyId)
		}
		if proxyID != "" && !strings.EqualFold(proxyID, "__direct__") {
			resolved := a.BrowserProxyResolveLocation(proxyID)
			if resolved.Ok {
				if geoSync.Timezone && strings.TrimSpace(resolved.Timezone) != "" {
					out = upsertLaunchArgFlag(out, "--timezone", strings.TrimSpace(resolved.Timezone))
				}
				if backend == config.FingerprintBackendClearcote {
					if geoSync.WebRTCIP && strings.TrimSpace(resolved.IP) != "" {
						out = upsertLaunchArgFlag(out, "--webrtc-ip", strings.TrimSpace(resolved.IP))
					}
					if geoSync.Geolocation && strings.TrimSpace(resolved.Location) != "" {
						out = upsertLaunchArgFlag(out, "--fingerprint-location", strings.TrimSpace(resolved.Location))
					}
				}
			}
		}
	}

	// Guard against fingerprint-chromium 150.0.7871.186 Canvas2D renderer crash when --lang
	// overrides host locale alongside --fingerprint noise. Keep --accept-lang (which sets
	// navigator.language/languages + HTTP Accept-Language + all 5 contexts cleanly).
	// This guard ONLY runs for active v2.1 persona bindings; legacy profiles return early above.
	if backend == config.FingerprintBackendFingerprintChromium && browserArgValue(out, "--accept-lang") != "" {
		out = stripLaunchArgFlag(out, "--lang")
	}

	return out, nil
}

func stripLaunchArgFlag(args []string, key string) []string {
	prefix := strings.ToLower(strings.TrimSpace(key))
	out := make([]string, 0, len(args))
	for _, arg := range args {
		if browserFingerprintArgKey(arg) == prefix {
			continue
		}
		out = append(out, arg)
	}
	return out
}

// sanitizePersonaExtraLaunchArgs removes flags known to crash a specific backend when
// combined with v2.1 persona bindings (specifically --disable-sync on fingerprint-chromium 150,
// which already strips Google Sync at build time and triggers a 100% Canvas2D renderer crash
// when paired with --accept-lang + --fingerprint). Legacy profiles return args untouched.
func (a *App) sanitizePersonaExtraLaunchArgs(profile *BrowserProfile, launchArgs []string) []string {
	if a == nil || a.browserMgr == nil || a.browserMgr.PersonaBindingDAO == nil || profile == nil || len(launchArgs) == 0 {
		return launchArgs
	}
	binding, err := a.browserMgr.PersonaBindingDAO.Get(profile.ProfileId)
	if err != nil || binding.Preset == "" || binding.Preset == string(persona.PresetLegacyPassthrough) {
		return launchArgs
	}
	core, _ := a.resolveBrowserCoreForFingerprintReport(profile.CoreId)
	if core.FingerprintBackend.LegacyDefault() != config.FingerprintBackendFingerprintChromium {
		return launchArgs
	}
	return stripLaunchArgFlag(launchArgs, "--disable-sync")
}

func upsertLaunchArgFlag(args []string, key, value string) []string {
	prefix := strings.ToLower(strings.TrimSpace(key))
	entry := key + "=" + value
	out := make([]string, 0, len(args)+1)
	replaced := false
	for _, arg := range args {
		if browserFingerprintArgKey(arg) == prefix {
			if !replaced {
				out = append(out, entry)
				replaced = true
			}
			continue
		}
		out = append(out, arg)
	}
	if !replaced {
		out = append(out, entry)
	}
	return out
}

func (a *App) defaultChromeMajorForTemplates() int {
	if a != nil && a.browserMgr != nil {
		if core, ok := a.resolveBrowserCoreForFingerprintReport(""); ok {
			if m := parseChromeMajor(a.browserMgr.GetChromeVersion(core.CorePath)); m > 0 {
				return m
			}
		}
	}
	return 150
}

func sanitizeTemplateFileName(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return "template"
	}
	var b strings.Builder
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}
