package backend

import (
	"ant-chrome/backend/internal/browser"
	"ant-chrome/backend/internal/logger"
	"fmt"
	"time"
)

func (a *App) BrowserInstanceStop(profileId string) (*BrowserProfile, error) {
	a.maintenanceMu.Lock()
	defer a.maintenanceMu.Unlock()
	unlockRuntimeOp := a.lockProfileRuntimeOperation(profileId)
	defer unlockRuntimeOp()
	profile, err := a.browserInstanceStopWithRuntimeLock(profileId, "manual_stop")
	if err == nil {
		a.updateLaunchReceipt(profileId, func(receipt *BrowserLaunchReceiptV2) {
			receipt.State = "stopped"
			receipt.FinishedAt = time.Now().UTC().Format(time.RFC3339Nano)
			receipt.DebugReady = false
		})
	}
	return profile, err
}

// browserInstanceStopWithRuntimeLock executes one stop transaction while the
// caller owns the per-profile lifecycle lock.
func (a *App) browserInstanceStopWithRuntimeLock(profileId, intent string) (*BrowserProfile, error) {
	log := logger.New("Browser")
	if intent != "app_shutdown" {
		a.browserMgr.InitData()
	}
	a.browserMgr.Mutex.Lock()
	profile, exists := a.browserMgr.Profiles[profileId]
	if !exists || profile == nil {
		a.browserMgr.Mutex.Unlock()
		return nil, fmt.Errorf("profile not found")
	}
	if !profile.Running && a.browserMgr.BrowserProcesses[profileId] == nil && (intent == "app_shutdown" || (profile.Pid <= 0 && profile.DebugPort <= 0 && browser.NormalizeProfileRuntimeState(profile) == browser.RuntimeStopped)) {
		snapshot := copyBrowserProfileSnapshot(profile)
		a.browserMgr.Mutex.Unlock()
		a.closeProfilePageSession(profileId)
		return snapshot, nil
	}

	cmd := a.browserMgr.BrowserProcesses[profileId]
	debugPort := profile.DebugPort
	pid := profile.Pid
	if pid <= 0 && cmd != nil && cmd.Process != nil {
		pid = cmd.Process.Pid
	}
	stopRun := profile.LastStartAt
	monitor := a.browserProcessMonitors[profileId]
	method := "cdp"
	if debugPort <= 0 {
		method = "process_tree"
	}
	var stopEvidence *processEvidenceHandle
	if pid > 0 {
		stopEvidence = openProcessEvidence(pid)
		defer stopEvidence.close()
	}
	userDataDir := a.browserMgr.ResolveUserDataDir(profile)
	a.requestBrowserStopLocked(profileId, profile, intent, method)
	log.Info("实例关闭请求", logger.F("event", "browser.stop_requested"), logger.F("critical", true), logger.F("profile_id", profileId), logger.F("run_id", stopRun), logger.F("pid", pid), logger.F("debug_port", debugPort), logger.F("stop_intent", intent), logger.F("stop_method", method))
	stoppingSnapshot := copyBrowserProfileSnapshot(profile)
	a.browserMgr.Mutex.Unlock()
	a.closeProfilePageSession(profileId)
	a.emitBrowserInstanceUpdated(stoppingSnapshot)

	// The monitor may finish before the stop operation returns (or vice versa).
	// Only the owner of the current run may publish its terminal state.
	finish := func() (*BrowserProfile, error) {
		proof := map[string]any{"state": "unknown", "exit_code": nil}
		if stopEvidence != nil {
			proof = stopEvidence.snapshot()
		}
		result := detachedExitResult(proof)
		if monitor != nil && monitor.cmd != nil && monitor.ownedDebugPort > 0 && monitor.HasExited() && result.ExitCode == nil {
			result = monitor.Result()
		}
		log.Info("实例关闭结果证据", logger.F("event", "browser.stop_result"), logger.F("critical", true), logger.F("profile_id", profileId), logger.F("run_id", stopRun), logger.F("stop_intent", intent), logger.F("stop_method", method), logger.F("process", proof), logger.F("exit_code", result.ExitCode))
		if monitor != nil {
			a.finishBrowserExit(profileId, stopRun, monitor, proof, result)
		} else {
			a.browserMgr.Mutex.Lock()
			if a.browserMgr.Profiles[profileId] == profile && profile.LastStartAt == stopRun && a.browserProcessMonitors[profileId] == nil {
				a.markProfileStoppedLocked(profileId, profile)
			}
			a.browserMgr.Mutex.Unlock()
			a.emitRuntimeEvent("browser:instance:stopped", profileId)
		}
		a.browserMgr.Mutex.Lock()
		defer a.browserMgr.Mutex.Unlock()
		snapshot := copyBrowserProfileSnapshot(profile)
		if snapshot.RuntimeState == browser.RuntimeFailed {
			return snapshot, fmt.Errorf("%s", snapshot.LastError)
		}
		return snapshot, nil
	}
	closedByCDP := tryCloseBrowserViaCDP(debugPort, 5*time.Second)
	if closedByCDP && waitBrowserRuntimeStopped(pid, debugPort, 5*time.Second) {
		return finish()
	}
	method = "process_tree"
	a.browserMgr.Mutex.Lock()
	if monitor != nil {
		if !a.browserProcessMonitorIsCurrentLocked(profileId, monitor) {
			a.browserMgr.Mutex.Unlock()
			return finish()
		}
		monitor.stopMethod = method
	}
	a.browserMgr.Mutex.Unlock()
	log.Info("关闭升级为进程清理", logger.F("event", "browser.stop_escalated"), logger.F("critical", true), logger.F("profile_id", profileId), logger.F("run_id", stopRun), logger.F("method", "managed_process_and_user_data_dir"), logger.F("cdp_close_succeeded", closedByCDP))
	if cmd != nil && cmd.Process != nil {
		if err := a.stopBrowserProcess(cmd); err != nil {
			log.Error("实例停止失败", logger.F("profile_id", profileId), logger.F("error", err))
			return a.markProfileStopFailed(profileId, err), err
		}
	}
	if terminated, err := terminateBrowserProcessesByUserDataDir(userDataDir, 5*time.Second); err != nil {
		log.Error("实例停止失败", logger.F("profile_id", profileId), logger.F("user_data_dir", userDataDir), logger.F("error", err))
		return a.markProfileStopFailed(profileId, err), err
	} else if terminated {
		log.Info("已清理实例用户数据目录关联的浏览器进程", logger.F("profile_id", profileId), logger.F("user_data_dir", userDataDir))
	}

	if !waitBrowserRuntimeStopped(pid, debugPort, 5*time.Second) {
		err := fmt.Errorf("实例停止失败：浏览器进程或调试端口在强制清理后仍处于活动状态（pid=%d, debugPort=%d）", pid, debugPort)
		log.Error("实例停止失败", logger.F("profile_id", profileId), logger.F("debug_port", debugPort), logger.F("reason", err.Error()))
		return a.markProfileStopFailed(profileId, err), err
	}

	return finish()
}

func (a *App) BrowserInstanceRestart(profileId string) (*BrowserProfile, error) {
	a.maintenanceMu.Lock()
	defer a.maintenanceMu.Unlock()
	unlockRuntimeOp := a.lockProfileRuntimeOperation(profileId)
	defer unlockRuntimeOp()

	if _, err := a.browserInstanceStopWithRuntimeLock(profileId, "user_restart"); err != nil {
		return nil, err
	}
	return a.browserInstanceStartWithRuntimeLock(profileId, nil, nil, false, false, false, "", "")
}
