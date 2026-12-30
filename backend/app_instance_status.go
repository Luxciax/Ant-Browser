package backend

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"ant-chrome/backend/internal/browser"
	"ant-chrome/backend/internal/logger"
)

func shouldDetectExternalBrowserRuntime(profile *BrowserProfile) bool {
	return profile != nil &&
		!profile.Running &&
		browser.NormalizeProfileRuntimeState(profile) == browser.RuntimeStopped
}

// Discovery can run CIM and CDP. Only apply its result to the same stopped generation.
func (a *App) recoverExternalRuntime(id string, detect func(string) (browserRuntimeDetection, bool)) {
	m := a.browserMgr
	m.Mutex.Lock()
	p := m.Profiles[id]
	if !shouldDetectExternalBrowserRuntime(p) {
		m.Mutex.Unlock()
		return
	}
	dir, run, stop := m.ResolveUserDataDir(p), p.LastStartAt, p.LastStopAt
	m.Mutex.Unlock()
	d, ok := detect(dir)
	if !ok || !d.DebugReady {
		return
	}
	m.Mutex.Lock()
	defer m.Mutex.Unlock()
	if m.Profiles[id] == p && shouldDetectExternalBrowserRuntime(p) && p.LastStartAt == run && p.LastStopAt == stop && m.ResolveUserDataDir(p) == dir {
		a.markProfileRunningLocked(id, p, nil, d.PID, d.DebugPort, true, "")
	}
}

func (a *App) BrowserInstanceStatus(profileId string) (*BrowserProfile, error) {
	a.recoverExternalRuntime(profileId, detectBrowserRuntimeByUserDataDir)
	a.browserMgr.Mutex.Lock()
	snapshot := copyBrowserProfileSnapshot(a.browserMgr.Profiles[profileId])
	provider := a.browserMgr.CodeProvider
	a.browserMgr.Mutex.Unlock()
	if snapshot == nil {
		return nil, fmt.Errorf("profile not found")
	}
	if provider != nil {
		if code, ok := provider.LookupCode(profileId); ok {
			snapshot.LaunchCode = code
		}
	}
	return snapshot, nil
}

func (a *App) BrowserInstanceOpenUrl(profileId string, targetUrl string) (bool, error) {
	profileId = strings.TrimSpace(profileId)
	normalizedTargetURL := strings.TrimSpace(targetUrl)
	if normalizedTargetURL == "" {
		return false, fmt.Errorf("打开地址失败：目标地址不能为空")
	}

	log := logger.New("Browser")
	a.recoverExternalRuntime(profileId, detectBrowserRuntimeByUserDataDir)

	a.browserMgr.Mutex.Lock()
	profile, exists := a.browserMgr.Profiles[profileId]
	if !exists {
		a.browserMgr.Mutex.Unlock()
		return false, fmt.Errorf("打开地址失败：未找到实例配置（ID=%s）。请刷新列表后重试。", profileId)
	}
	trackedCmd := a.browserMgr.BrowserProcesses[profileId]
	if !profile.Running {
		state := browser.NormalizeProfileRuntimeState(profile)
		a.browserMgr.Mutex.Unlock()
		return false, fmt.Errorf("打开地址失败：实例当前状态为 %s，请等待运行就绪或重新启动实例。", state)
	}
	snapshot := copyBrowserProfileSnapshot(profile)
	a.browserMgr.Mutex.Unlock()
	if !isBrowserProfileLive(snapshot, trackedCmd) {
		a.browserMgr.Mutex.Lock()
		if a.browserMgr.Profiles[profileId] != profile || profile.LastStartAt != snapshot.LastStartAt || !profile.Running || profile.Pid != snapshot.Pid || profile.DebugPort != snapshot.DebugPort || a.browserProcessMonitors[profileId] != nil {
			a.browserMgr.Mutex.Unlock()
			return false, fmt.Errorf("实例状态变化或暂时无法连接，请稍后重试")
		}
		staleDebugPort := profile.DebugPort
		stalePID := profile.Pid
		a.markProfileStoppedLocked(profileId, profile)
		const message = "打开地址失败：检测到实例运行状态已失效，请先重新启动实例。"
		profile.LastError = message
		a.browserMgr.Mutex.Unlock()

		log.Warn("检测到实例运行状态已失效，取消复用打开地址",
			logger.F("profile_id", profileId),
			logger.F("debug_port", staleDebugPort),
			logger.F("pid", stalePID),
		)
		a.emitRuntimeEvent("browser:instance:stopped", profileId)
		return false, fmt.Errorf("%s", message)
	}

	fingerprintExpectedArgs := a.fingerprintCheckExpectedArgsFromProfile(snapshot)
	normalizedTargetURL = a.resolveFingerprintCheckStartURLForExpectedArgsAndProfile(snapshot.ProfileId, fingerprintExpectedArgs, snapshot, normalizedTargetURL)
	if err := a.validateBrowserStartURL(normalizedTargetURL); err != nil {
		return false, fmt.Errorf("打开地址失败：%w", err)
	}

	if snapshot.DebugReady && snapshot.DebugPort > 0 {
		if err := createBrowserStartTarget(snapshot.DebugPort, normalizedTargetURL); err == nil {
			log.Info("复用运行中实例通过 CDP 打开地址",
				logger.F("profile_id", profileId),
				logger.F("debug_port", snapshot.DebugPort),
				logger.F("target_url", normalizedTargetURL),
			)
			return true, nil
		} else {
			log.Warn("运行中实例通过 CDP 打开地址失败，回退到浏览器进程唤起",
				logger.F("profile_id", profileId),
				logger.F("debug_port", snapshot.DebugPort),
				logger.F("target_url", normalizedTargetURL),
				logger.F("error", err.Error()),
			)
		}
	}

	if err := a.openBrowserWindowForRunningProfile(snapshot, nil, []string{normalizedTargetURL}); err != nil {
		openErr := fmt.Errorf("打开地址失败：实例运行中，但复用现有会话打开页面失败：%w", err)
		log.Error("运行中实例打开地址失败",
			logger.F("profile_id", profileId),
			logger.F("debug_ready", snapshot.DebugReady),
			logger.F("debug_port", snapshot.DebugPort),
			logger.F("target_url", normalizedTargetURL),
			logger.F("error", err.Error()),
			logger.F("reason", openErr.Error()),
		)
		return false, openErr
	}

	log.Info("复用运行中实例通过浏览器进程打开地址",
		logger.F("profile_id", profileId),
		logger.F("debug_ready", snapshot.DebugReady),
		logger.F("debug_port", snapshot.DebugPort),
		logger.F("target_url", normalizedTargetURL),
	)
	return true, nil
}

func (a *App) BrowserInstanceGetTabs(profileId string) ([]BrowserTab, error) {
	debugPort, err := a.getDebugPort(profileId)
	if err != nil {
		return nil, err
	}
	body, err := cdpGetEndpointBody(debugPort, "/json/list")
	if err != nil {
		return nil, fmt.Errorf("读取浏览器标签页失败: %w", err)
	}
	var targets []cdpTarget
	if err := json.Unmarshal(body, &targets); err != nil {
		return nil, fmt.Errorf("解析浏览器标签页失败: %w", err)
	}
	tabs := make([]BrowserTab, 0, len(targets))
	activeFound := false
	for _, target := range targets {
		if strings.TrimSpace(target.Type) != "page" || strings.TrimSpace(target.ID) == "" {
			continue
		}
		active := false
		if !activeFound && strings.TrimSpace(target.WebSocketDebuggerUrl) != "" {
			active = cdpTargetHasFocus(target.WebSocketDebuggerUrl)
			activeFound = activeFound || active
		}
		tabs = append(tabs, BrowserTab{
			TabId:  target.ID,
			Title:  target.Title,
			Url:    target.URL,
			Active: active,
		})
	}
	return tabs, nil
}

func cdpTargetHasFocus(wsURL string) bool {
	conn, err := cdpDialWebSocket(strings.TrimSpace(wsURL))
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(750 * time.Millisecond))
	msg := cdpMessage{
		Id:     1,
		Method: "Runtime.evaluate",
		Params: map[string]any{
			"expression":    "document.hasFocus()",
			"returnByValue": true,
		},
	}
	if err := conn.WriteJSON(msg); err != nil {
		return false
	}
	response, err := readCDPResponseForID(conn, msg.Id)
	if err != nil || response.Error != nil {
		return false
	}
	remote, ok := response.Result["result"].(map[string]any)
	if !ok {
		return false
	}
	value, _ := remote["value"].(bool)
	return value
}
