package backend

import (
	"ant-chrome/backend/internal/browser"
	"ant-chrome/backend/internal/config"
	"ant-chrome/backend/internal/logger"
	"context"
	"fmt"
	"os"
	"strings"
	"time"
)

type browserStartInput struct {
	ProfileID            string
	ExtraLaunchArgs      []string
	StartURLs            []string
	SkipDefaultStartURLs bool
	PreferVisibleWindow  bool
	ForceDirectProxy     bool
	TemporaryProxyID     string
	TemporaryProxyConfig string
}

type browserStartPlan struct {
	profile          *BrowserProfile
	chromeBinaryPath string
	userDataDir      string
	args             []string

	deferredStartTargets []string
	deferredStartNewTabs bool
	effectiveProxy       string
	acquiredProxyBridge  profileProxyBridgeRef
	releaseProxyBridge   bool
	extensionWarning     string
	assignedDebugPort    int
	startReadyTimeout    time.Duration
	startStableWindow    time.Duration
	maxStartAttempts     int
	totalReadyTimeout    time.Duration
	publicPlan           BrowserLaunchPlanV2
}

func newBrowserStartInput(profileID string, extraLaunchArgs []string, startURLs []string, skipDefaultStartURLs bool, preferVisibleWindow bool, forceDirectProxy bool, proxyID string, proxyConfig string) browserStartInput {
	normalizedExtraLaunchArgs := normalizeNonEmptyStrings(extraLaunchArgs)

	return browserStartInput{
		ProfileID:            profileID,
		ExtraLaunchArgs:      normalizedExtraLaunchArgs,
		StartURLs:            normalizeNonEmptyStrings(startURLs),
		SkipDefaultStartURLs: skipDefaultStartURLs,
		PreferVisibleWindow:  preferVisibleWindow,
		ForceDirectProxy:     forceDirectProxy,
		TemporaryProxyID:     strings.TrimSpace(proxyID),
		TemporaryProxyConfig: strings.TrimSpace(proxyConfig),
	}
}

func (input browserStartInput) hasTemporaryProxy() bool {
	return strings.TrimSpace(input.TemporaryProxyID) != "" || strings.TrimSpace(input.TemporaryProxyConfig) != ""
}

func (plan *browserStartPlan) releaseBridgeIfNeeded(a *App) {
	if plan == nil || a == nil {
		return
	}
	if plan.releaseProxyBridge {
		a.releaseProxyBridgeRef(plan.acquiredProxyBridge)
	}
}

func (a *App) resolveBrowserStartProfile(input browserStartInput) (*BrowserProfile, bool, error) {
	log := logger.New("Browser")

	profile, exists := a.browserMgr.Profiles[input.ProfileID]
	if !exists {
		err := fmt.Errorf("实例启动失败：未找到实例配置（ID=%s）。请刷新列表后重试。", input.ProfileID)
		log.Error("实例不存在", logger.F("profile_id", input.ProfileID), logger.F("reason", err.Error()))
		return nil, false, err
	}
	// The caller holds the per-profile lifecycle lock. Release the shared
	// manager lock for storage, process discovery and CDP calls.
	snapshot := copyBrowserProfileSnapshot(profile)
	cmd := a.browserMgr.BrowserProcesses[input.ProfileID]
	a.browserMgr.Mutex.Unlock()
	code := a.ensureProfileLaunchCode(snapshot)
	live := isBrowserProfileLive(snapshot, cmd)
	a.browserMgr.Mutex.Lock()
	if a.browserMgr.Profiles[input.ProfileID] != profile || profile.LastStartAt != snapshot.LastStartAt {
		return nil, false, fmt.Errorf("实例已变化，请重新启动")
	}
	if profile.LaunchCode == "" {
		profile.LaunchCode = code
	}

	if !profile.Running {
		return profile, false, nil
	}

	if !live && a.browserProcessMonitors[input.ProfileID] != nil {
		return profile, true, fmt.Errorf("实例进程状态确认中，请稍后重试")
	}
	if !live {
		log.Info("检测到实例运行状态已失效，准备重新启动",
			logger.F("profile_id", input.ProfileID),
			logger.F("pid", profile.Pid),
			logger.F("debug_port", profile.DebugPort),
		)
		a.markProfileStoppedLocked(input.ProfileID, profile)
		return profile, false, nil
	}

	if len(normalizeNonEmptyStrings(input.StartURLs)) == 0 && len(normalizeNonEmptyStrings(input.ExtraLaunchArgs)) == 0 {
		if a.launchServer != nil && profile.DebugReady {
			a.launchServer.SetActiveProfile(profile)
		}
		a.emitBrowserInstanceStarted(profile, true)
		return profile, true, nil
	}

	a.browserMgr.Mutex.Unlock()
	fingerprintExpectedArgs := a.fingerprintCheckExpectedArgsForRunningProfile(snapshot, input.ExtraLaunchArgs)
	resolvedStartURLs := a.resolveFingerprintCheckStartURLsForExpectedArgsAndProfile(snapshot.ProfileId, fingerprintExpectedArgs, snapshot, input.StartURLs)
	err := a.openBrowserTabForRunningProfile(snapshot, input.ExtraLaunchArgs, resolvedStartURLs)
	a.browserMgr.Mutex.Lock()
	if a.browserMgr.Profiles[input.ProfileID] != profile || !profile.Running || profile.LastStartAt != snapshot.LastStartAt {
		return nil, false, fmt.Errorf("实例已退出或发生变化")
	}
	if err != nil {
		startErr := fmt.Errorf("实例已在运行，但新标签打开失败：%w", err)
		log.Error("运行中实例新标签打开失败",
			logger.F("profile_id", input.ProfileID),
			logger.F("debug_port", profile.DebugPort),
			logger.F("error", err.Error()),
			logger.F("reason", startErr.Error()),
		)
		profile.LastError = startErr.Error()
		return profile, true, startErr
	}

	if a.launchServer != nil && profile.DebugReady {
		a.launchServer.SetActiveProfile(profile)
	}
	a.emitBrowserInstanceStarted(profile, true)
	return profile, true, nil
}

func (a *App) prepareBrowserStartPlan(ctx context.Context, input browserStartInput, profile *BrowserProfile) (*browserStartPlan, error) {
	if err := browserStartContextError(ctx, "准备启动计划"); err != nil {
		return nil, err
	}
	bookmarks := a.BookmarkList()
	sanitizedProfileLaunchArgs, sanitizedExtraLaunchArgs, fingerprintLaunchArgs, chromeBinaryPath, userDataDir, err := a.prepareBrowserLaunchContext(ctx, input, profile, bookmarks)
	if err != nil {
		return nil, err
	}
	if err := browserStartContextError(ctx, "准备浏览器运行环境"); err != nil {
		return nil, err
	}

	effectiveProxy, acquiredProxyBridge, releaseProxyBridge, err := a.resolveBrowserStartProxy(input, profile)
	if err != nil {
		return nil, err
	}
	networkPolicy, policyErr := a.browserMgr.GetNetworkPolicy(input.ProfileID)
	if policyErr != nil {
		if releaseProxyBridge {
			a.releaseProxyBridgeRef(acquiredProxyBridge)
		}
		return nil, fmt.Errorf("实例启动失败：读取 NetworkPolicy 失败: %w", policyErr)
	}
	fingerprintLaunchArgs = mergeNetworkPolicyLaunchArgs(fingerprintLaunchArgs, networkPolicy)
	if err := validateEffectiveNetworkPolicy(networkPolicy, configuredNetworkMode(profile, input), effectiveNetworkMode(effectiveProxy)); err != nil {
		if releaseProxyBridge {
			a.releaseProxyBridgeRef(acquiredProxyBridge)
		}
		return nil, fmt.Errorf("实例启动失败：%w", err)
	}
	fingerprintLaunchArgs, err = a.applyActivePersonaLaunchPolicy(profile, input, effectiveProxy, fingerprintLaunchArgs)
	if err != nil {
		if releaseProxyBridge {
			a.releaseProxyBridgeRef(acquiredProxyBridge)
		}
		profile.LastError = err.Error()
		return nil, fmt.Errorf("实例启动失败：%w", err)
	}
	sanitizedProfileLaunchArgs = a.sanitizePersonaExtraLaunchArgs(profile, sanitizedProfileLaunchArgs)
	sanitizedExtraLaunchArgs = a.sanitizePersonaExtraLaunchArgs(profile, sanitizedExtraLaunchArgs)
	if err := browserStartContextError(ctx, "准备代理桥接"); err != nil {
		if releaseProxyBridge {
			a.releaseProxyBridgeRef(acquiredProxyBridge)
		}
		return nil, err
	}

	startReadyTimeout, startStableWindow := a.browserStartTimingSettings()
	maxStartAttempts := browserStartAttemptCount()
	totalReadyTimeout := time.Duration(maxStartAttempts) * (startReadyTimeout + startStableWindow)
	restoreLastSession := profileRestoreLastSession(profile, a.config)
	fingerprintExpectedArgs := combineFingerprintExpectedArgs(fingerprintLaunchArgs, sanitizedProfileLaunchArgs, sanitizedExtraLaunchArgs)
	defaultStartURLs := a.resolveFingerprintCheckStartURLsForExpectedArgsAndProfile(profile.ProfileId, fingerprintExpectedArgs, profile, mergeStartURLs(browserDefaultStartURLs(a.config), bookmarkStartURLs(bookmarks)))
	startURLs := a.resolveFingerprintCheckStartURLsForExpectedArgsAndProfile(profile.ProfileId, fingerprintExpectedArgs, profile, input.StartURLs)
	if err := a.validateBrowserStartURLs(startURLs); err != nil {
		if releaseProxyBridge {
			a.releaseProxyBridgeRef(acquiredProxyBridge)
		}
		profile.LastError = err.Error()
		return nil, err
	}
	if err := a.validateBrowserStartURLs(defaultStartURLs); err != nil {
		if releaseProxyBridge {
			a.releaseProxyBridgeRef(acquiredProxyBridge)
		}
		profile.LastError = err.Error()
		return nil, err
	}
	launchTargets, deferredStartTargets, deferredStartNewTabs := buildBrowserLaunchTargets(
		startURLs,
		defaultStartURLs,
		input.SkipDefaultStartURLs,
		restoreLastSession,
		browserLightStartEnabled(a.config),
	)

	assignedDebugPort, err := nextAvailablePort()
	if err != nil {
		if releaseProxyBridge {
			a.releaseProxyBridgeRef(acquiredProxyBridge)
		}
		startErr := fmt.Errorf("实例启动失败：本地调试端口分配失败。原因：%v。请关闭占用端口的程序后重试。", err)
		logger.New("Browser").Error("调试端口分配失败",
			logger.F("profile_id", input.ProfileID),
			logger.F("error", err.Error()),
			logger.F("reason", startErr.Error()),
		)
		profile.LastError = startErr.Error()
		return nil, startErr
	}

	extensionDirs, extensionWarnings, extensionErr := a.browserMgr.PrepareProfileExtensionsContext(ctx, profile, chromeBinaryPath, userDataDir, nil)
	if extensionErr != nil {
		if releaseProxyBridge {
			a.releaseProxyBridgeRef(acquiredProxyBridge)
		}
		return nil, fmt.Errorf("实例启动失败：插件准备被中断：%w", extensionErr)
	}
	if err := browserStartContextError(ctx, "准备实例插件"); err != nil {
		if releaseProxyBridge {
			a.releaseProxyBridgeRef(acquiredProxyBridge)
		}
		return nil, err
	}
	extensionWarning := joinBrowserStartExtensionWarnings(extensionWarnings)
	instanceArgs := buildBrowserLaunchArgs(userDataDir, assignedDebugPort, effectiveProxy, extensionDirs, fingerprintLaunchArgs, sanitizedProfileLaunchArgs, sanitizedExtraLaunchArgs, launchTargets, restoreLastSession)

	plan := &browserStartPlan{
		profile:              profile,
		chromeBinaryPath:     chromeBinaryPath,
		userDataDir:          userDataDir,
		args:                 instanceArgs,
		deferredStartTargets: deferredStartTargets,
		deferredStartNewTabs: deferredStartNewTabs,
		effectiveProxy:       effectiveProxy,
		acquiredProxyBridge:  acquiredProxyBridge,
		releaseProxyBridge:   releaseProxyBridge,
		extensionWarning:     extensionWarning,
		assignedDebugPort:    assignedDebugPort,
		startReadyTimeout:    startReadyTimeout,
		startStableWindow:    startStableWindow,
		maxStartAttempts:     maxStartAttempts,
		totalReadyTimeout:    totalReadyTimeout,
	}
	plan.publicPlan = a.buildLaunchPlanV2(input, plan, len(fingerprintLaunchArgs), len(launchTargets), restoreLastSession)
	return plan, nil
}

func joinBrowserStartExtensionWarnings(warnings []error) string {
	if len(warnings) == 0 {
		return ""
	}
	parts := make([]string, 0, len(warnings))
	for _, warning := range warnings {
		if warning == nil {
			continue
		}
		parts = append(parts, strings.TrimSpace(warning.Error()))
	}
	joined := strings.Join(parts, "；")
	if len(joined) > 500 {
		joined = joined[:500] + "…"
	}
	return joined
}

func (a *App) fingerprintCheckExpectedArgsForRunningProfile(profile *BrowserProfile, _ []string) []string {
	return a.fingerprintCheckExpectedArgsFromLockedProfile(profile)
}

func (a *App) prepareBrowserLaunchContext(ctx context.Context, input browserStartInput, profile *BrowserProfile, bookmarks []BrowserBookmark) ([]string, []string, []string, string, string, error) {
	log := logger.New("Browser")
	if err := browserStartContextError(ctx, "准备启动参数"); err != nil {
		return nil, nil, nil, "", "", err
	}

	sanitizedProfileLaunchArgs, managedProfileArgs := sanitizeManagedLaunchArgs(profile.LaunchArgs)
	sanitizedExtraLaunchArgs, managedExtraArgs := sanitizeManagedLaunchArgs(input.ExtraLaunchArgs)
	logManagedLaunchArgOverrides(log, input.ProfileID, "profile.launchArgs", managedProfileArgs)
	logManagedLaunchArgOverrides(log, input.ProfileID, "start.extraLaunchArgs", managedExtraArgs)

	a.browserMgr.Mutex.Lock()
	profileBeforeDefaults := *profile
	defaultsChanged := a.browserMgr.ApplyDefaults(profile)
	if defaultsChanged {
		if err := a.browserMgr.SaveProfiles(); err != nil {
			*profile = profileBeforeDefaults
			a.browserMgr.Mutex.Unlock()
			startErr := fmt.Errorf("实例启动失败：保存默认实例配置失败: %w", err)
			profile.LastError = startErr.Error()
			return nil, nil, nil, "", "", startErr
		}
	}
	a.browserMgr.Mutex.Unlock()

	chromeBinaryPath, err := a.browserMgr.ResolveChromeBinary(profile)
	if err != nil {
		startErr := fmt.Errorf("实例启动失败：%w", err)
		log.Error("内核路径解析失败",
			logger.F("profile_id", input.ProfileID),
			logger.F("error", err.Error()),
			logger.F("reason", startErr.Error()),
		)
		profile.LastError = startErr.Error()
		return nil, nil, nil, "", "", startErr
	}

	userDataDir, err := a.browserMgr.ResolveUserDataDirChecked(profile)
	if err != nil {
		return nil, nil, nil, "", "", fmt.Errorf("实例启动失败：%w", err)
	}
	if err := os.MkdirAll(userDataDir, 0o755); err != nil {
		startErr := fmt.Errorf("实例启动失败：无法创建用户数据目录 %s。原因：%w。请检查目录权限或路径配置。", userDataDir, err)
		log.Error("用户数据目录创建失败",
			logger.F("profile_id", input.ProfileID),
			logger.F("dir", userDataDir),
			logger.F("error", err.Error()),
			logger.F("reason", startErr.Error()),
		)
		profile.LastError = startErr.Error()
		return nil, nil, nil, "", "", startErr
	}

	fingerprintReport := a.buildBrowserFingerprintCapabilityReport(input.ProfileID, profile.CoreId, profile.FingerprintArgs)
	fingerprintLaunchArgs, managedFingerprintArgs := sanitizeManagedLaunchArgs(fingerprintReport.LaunchArgs)
	logManagedLaunchArgOverrides(log, input.ProfileID, "profile.fingerprintArgs", managedFingerprintArgs)
	if fingerprintReport.FingerprintBackend == config.FingerprintBackendClearcote {
		fingerprintLaunchArgs, err = prepareClearcoteProfileArgs(profile.FingerprintArgs, fingerprintLaunchArgs)
		if err != nil {
			return nil, nil, nil, "", "", fmt.Errorf("实例启动失败：%w", err)
		}
	}
	fingerprintExpectedArgs := combineFingerprintExpectedArgs(fingerprintLaunchArgs, sanitizedProfileLaunchArgs, sanitizedExtraLaunchArgs)
	runtimeBookmarks, fingerprintBookmarkURL, bookmarkErr := a.runtimeBookmarksForProfileExpectedArgsAndProfile(profile.ProfileId, fingerprintExpectedArgs, profile, bookmarks)
	if bookmarkErr != nil {
		log.Error("指纹检测书签生成失败", logger.F("profile_id", input.ProfileID), logger.F("error", bookmarkErr.Error()))
		runtimeBookmarks = bookmarks
	}
	if fingerprintBookmarkURL != "" {
		if _, err := browser.ReplaceBookmarkURL(userDataDir, fingerprintCheckBookmarkURL, fingerprintBookmarkURL); err != nil {
			log.Warn("旧指纹检测书签更新失败", logger.F("profile_id", input.ProfileID), logger.F("error", err.Error()))
		}
	}
	if err := browser.EnsureDefaultBookmarks(userDataDir, runtimeBookmarks); err != nil {
		log.Error("默认书签写入失败", logger.F("error", err.Error()))
	}
	if err := writeBrowserLanguagePreferences(userDataDir, fingerprintLaunchArgs); err != nil {
		log.Error("浏览器语言偏好写入失败", logger.F("profile_id", input.ProfileID), logger.F("error", err.Error()))
	}
	if err := browserStartContextError(ctx, "写入浏览器运行配置"); err != nil {
		return nil, nil, nil, "", "", err
	}

	if detection, ok := detectBrowserRuntimeByUserDataDir(userDataDir); ok && detection.DebugReady {
		a.browserMgr.Mutex.Lock()
		a.markProfileLastLaunchArgsLocked(profile, nil)
		a.markProfileRunningLocked(input.ProfileID, profile, nil, detection.PID, detection.DebugPort, true, "")
		a.browserMgr.Mutex.Unlock()
		log.Warn("检测到同一用户数据目录已有浏览器运行，已接管为当前实例状态",
			logger.F("profile_id", input.ProfileID),
			logger.F("user_data_dir", userDataDir),
			logger.F("pid", detection.PID),
			logger.F("debug_port", detection.DebugPort),
		)
		if len(normalizeNonEmptyStrings(input.StartURLs)) == 0 && len(normalizeNonEmptyStrings(input.ExtraLaunchArgs)) == 0 {
			return nil, nil, nil, "", "", errBrowserStartHandledByRecoveredRuntime
		}
		fingerprintExpectedArgs := a.fingerprintCheckExpectedArgsForRunningProfile(profile, input.ExtraLaunchArgs)
		resolvedStartURLs := a.resolveFingerprintCheckStartURLsForExpectedArgsAndProfile(profile.ProfileId, fingerprintExpectedArgs, profile, input.StartURLs)
		if err := a.openBrowserTabForRunningProfile(profile, input.ExtraLaunchArgs, resolvedStartURLs); err != nil {
			startErr := fmt.Errorf("实例已在运行，但新标签打开失败：%w", err)
			profile.LastError = startErr.Error()
			return nil, nil, nil, "", "", startErr
		}
		return nil, nil, nil, "", "", errBrowserStartHandledByRecoveredRuntime
	}
	if err := browserStartContextError(ctx, "检测已有浏览器进程"); err != nil {
		return nil, nil, nil, "", "", err
	}

	// 同一用户数据目录存在无法通过调试端口接管的残留浏览器进程时
	// （例如旧版本插件安装助手抢占成为实例进程，或状态丢失后的残留），
	// 后续启动会被 Chrome 单实例机制交接而误报“就绪前退出”，启动前清理。
	cleanupTimeout, timeoutErr := browserStartRemainingTimeout(ctx, 5*time.Second)
	if timeoutErr != nil {
		return nil, nil, nil, "", "", timeoutErr
	}
	if terminated, terminateErr := terminateBrowserUserDataOrphans(userDataDir, cleanupTimeout); terminateErr != nil {
		log.Warn("清理无调试端口的残留浏览器进程失败",
			logger.F("profile_id", input.ProfileID),
			logger.F("user_data_dir", userDataDir),
			logger.F("error", terminateErr.Error()),
		)
	} else if terminated {
		log.Warn("检测到无调试端口的残留浏览器进程，已结束并重新启动实例",
			logger.F("profile_id", input.ProfileID),
			logger.F("user_data_dir", userDataDir),
		)
	}
	if err := browserStartContextError(ctx, "清理残留浏览器进程"); err != nil {
		return nil, nil, nil, "", "", err
	}

	// restore_last_session 只控制本次启动是否请求 Chromium 恢复历史会话。
	// 禁用恢复绝不能删除 Default/Sessions；否则用户重新开启恢复后也无法找回普通标签页。

	return sanitizedProfileLaunchArgs, sanitizedExtraLaunchArgs, fingerprintLaunchArgs, chromeBinaryPath, userDataDir, nil
}

func browserStartContextError(ctx context.Context, stage string) error {
	if ctx == nil || ctx.Err() == nil {
		return nil
	}
	return fmt.Errorf("实例启动失败：%s超时或被取消：%w", stage, ctx.Err())
}

func browserStartRemainingTimeout(ctx context.Context, fallback time.Duration) (time.Duration, error) {
	if err := browserStartContextError(ctx, "启动准备"); err != nil {
		return 0, err
	}
	if ctx == nil {
		return fallback, nil
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		return fallback, nil
	}
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return 0, fmt.Errorf("实例启动失败：启动准备超时或被取消：%w", context.DeadlineExceeded)
	}
	if fallback <= 0 || remaining < fallback {
		return remaining, nil
	}
	return fallback, nil
}

func buildBrowserLaunchArgs(userDataDir string, debugPort int, effectiveProxy string, extensionDirs []string, fingerprintLaunchArgs []string, sanitizedProfileLaunchArgs []string, sanitizedExtraLaunchArgs []string, launchTargets []string, restoreLastSession bool) []string {
	args := []string{
		fmt.Sprintf("--user-data-dir=%s", userDataDir),
		fmt.Sprintf("--remote-debugging-port=%d", debugPort),
		"--disable-session-crashed-bubble",
		"--disable-background-mode",
	}
	if restoreLastSession {
		args = append(args, "--restore-last-session")
	}

	if effectiveProxy == "direct://" {
		args = append(args, "--no-proxy-server")
	} else if effectiveProxy != "" {
		args = append(args, fmt.Sprintf("--proxy-server=%s", effectiveProxy))
	}
	if extensionArg := strings.Join(normalizeNonEmptyStrings(extensionDirs), ","); extensionArg != "" {
		args = append(args, fmt.Sprintf("--load-extension=%s", extensionArg))
	}

	// Defense in depth: every caller-supplied argument list is filtered
	// again at the last assembly boundary. The system-owned arguments above
	// are not passed through this filter.
	fingerprintLaunchArgs, _ = sanitizeManagedLaunchArgs(fingerprintLaunchArgs)
	sanitizedProfileLaunchArgs, _ = sanitizeManagedLaunchArgs(sanitizedProfileLaunchArgs)
	sanitizedExtraLaunchArgs, _ = sanitizeManagedLaunchArgs(sanitizedExtraLaunchArgs)
	args = append(args, fingerprintLaunchArgs...)
	args = append(args, sanitizedProfileLaunchArgs...)
	args = append(args, sanitizedExtraLaunchArgs...)
	return browser.BuildLaunchArgs(filterLaunchNoiseArgs(args), launchTargets)
}
