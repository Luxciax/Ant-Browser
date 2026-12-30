package backend

import (
	"ant-chrome/backend/internal/logger"
	"fmt"
	"time"
)

func (a *App) waitBrowserProcess(profileId string, monitor *browserProcessMonitor) {
	proof := a.observeManagedProcessHealth(profileId, monitor)
	if !monitor.HasExited() && (!a.browserProcessMonitorIsCurrent(profileId, monitor) || (a.ctx != nil && a.ctx.Err() != nil)) {
		return
	}
	err := monitor.Wait()
	if !a.browserProcessMonitorIsCurrent(profileId, monitor) {
		return
	}

	log := logger.New("Browser")
	result := monitor.Result()
	log.Info("浏览器启动进程退出", logger.F("event", "browser.launcher_exited"), logger.F("critical", true), logger.F("profile_id", profileId), logger.F("run_id", monitor.runID), logger.F("exit_code", result.ExitCode), logger.F("error", err), logger.F("stderr_tail", result.StderrTail), logger.F("process", proof))
	debugPort := 0
	profileName := profileId
	shouldMonitorDetached := false

	a.browserMgr.Mutex.Lock()
	if !a.browserProcessMonitorIsCurrentLocked(profileId, monitor) {
		a.browserMgr.Mutex.Unlock()
		return
	}
	profile, exists := a.browserMgr.Profiles[profileId]
	wasRunning := exists && profile.Running
	if exists {
		profileName = profile.ProfileName
		debugPort = profile.DebugPort
	}
	a.browserMgr.Mutex.Unlock()

	// Wait has confirmed exit. A verified listener was the browser itself,
	// so neither launcher grace nor an unrelated CIM scan is needed.
	if wasRunning && debugPort > 0 && monitor.ownedDebugPort != debugPort && !a.browserStopPending(profileId, monitor) {
		snapshot, changed := a.waitForBrowserDebugReadyForMonitor(profileId, debugPort, browserLauncherDetachGraceWindow, monitor)
		if warningSnapshot, warningChanged := a.finalizeDeferredStartTargetsForMonitor(profileId, debugPort, monitor); warningSnapshot != nil {
			snapshot = warningSnapshot
			changed = changed || warningChanged
		}
		if snapshot != nil && changed {
			if !a.browserProcessMonitorIsCurrent(profileId, monitor) {
				return
			}
			log.Info("浏览器启动器进程退出后，调试接口延迟就绪",
				logger.F("profile_id", profileId),
				logger.F("debug_port", debugPort),
			)
			a.emitBrowserInstanceUpdated(snapshot)
		}

		reachable := canConnectDebugPort(debugPort, 250*time.Millisecond)
		a.browserMgr.Mutex.Lock()
		profile, exists = a.browserMgr.Profiles[profileId]
		if !a.browserProcessMonitorIsCurrentLocked(profileId, monitor) {
			a.browserMgr.Mutex.Unlock()
			return
		}
		if exists && profile.Running && profile.DebugPort == debugPort && profile.DebugReady && reachable {
			delete(a.browserMgr.BrowserProcesses, profileId)
			// Resolve the real browser identity in waitDetachedBrowser. Do not
			// discard PID and replace process evidence with a port-only heuristic.
			shouldMonitorDetached = true
		}
		a.browserMgr.Mutex.Unlock()
		if !shouldMonitorDetached {
			handle, proof := a.attachBrowserEvidence(profileId, monitor.runID, debugPort)
			if handle != nil {
				handle.close()
			}
			shouldMonitorDetached = proof["state"] == "alive" || proof["reason"] == "process_discovery_failed"
		}
		if shouldMonitorDetached {
			log.Info("浏览器启动器已退出，开始跟踪实际浏览器进程",
				logger.F("profile_id", profileId),
				logger.F("profile_name", profileName),
				logger.F("debug_port", debugPort),
				logger.F("run_id", monitor.runID),
			)
			a.waitDetachedBrowser(profileId, debugPort, monitor)
			return
		}
	}

	a.finishBrowserExit(profileId, monitor.runID, monitor, proof, result)
}

func (a *App) waitDetachedBrowser(profileId string, debugPort int, monitor *browserProcessMonitor) {
	a.monitorDetachedEvidence(profileId, debugPort, monitor)
}

// Stop requests belong to one monitored run. Access them under browserMgr.Mutex,
// alongside the profile transition, so a stale observer cannot consume a new run.
func (a *App) requestBrowserStopLocked(id string, p *BrowserProfile, intent, method string) {
	if m := a.browserProcessMonitors[id]; m != nil {
		if m.stopIntent == "" {
			m.stopIntent = intent
			m.stopRequestedAt = time.Now()
		}
		m.stopMethod = method
	}
	a.markProfileStoppingLocked(p)
}

func (a *App) browserStopPending(id string, m *browserProcessMonitor) bool {
	a.browserMgr.Mutex.Lock()
	defer a.browserMgr.Mutex.Unlock()
	return !a.browserProcessMonitorIsCurrentLocked(id, m) || m.stopIntent != ""
}

func classifyBrowserExit(intent string, code *int, waitErr error) string {
	switch intent {
	case "manual_stop", "user_restart", "app_shutdown":
		return "requested_stop"
	}
	if code != nil {
		if *code == 0 {
			return "normal_exit"
		}
		return "unexpected_exit"
	}
	if waitErr != nil {
		return "unexpected_exit"
	}
	return "unknown"
}

func (a *App) finishBrowserExit(id, run string, m *browserProcessMonitor, proof map[string]any, result browserProcessExitResult) {
	a.browserMgr.Mutex.Lock()
	p := a.browserMgr.Profiles[id]
	if p == nil || p.LastStartAt != run || !a.browserProcessMonitorIsCurrentLocked(id, m) {
		a.browserMgr.Mutex.Unlock()
		return
	}
	intent, method := m.stopIntent, m.stopMethod
	if !result.exitedAt.IsZero() && result.exitedAt.Before(m.stopRequestedAt) {
		intent, method = "", ""
	}
	outcome := classifyBrowserExit(intent, result.ExitCode, result.Err)
	if intent == "" {
		intent = outcome
		method = "none"
	}
	crashed := outcome == "unexpected_exit"
	var code any
	if result.ExitCode != nil {
		code = *result.ExitCode
	}
	if crashed {
		reason := fmt.Errorf("浏览器进程异常退出：%v", result.Err)
		if result.ExitCode != nil {
			reason = fmt.Errorf("浏览器进程异常退出：0x%08X", uint32(*result.ExitCode))
		}
		a.markProfileFailedLocked(id, p, reason)
	} else {
		a.markProfileStoppedLocked(id, p)
		if outcome == "unknown" {
			p.RuntimeWarning = "浏览器进程已退出，退出原因未知"
		}
	}
	snapshot := copyBrowserProfileSnapshot(p)
	a.browserMgr.Mutex.Unlock()
	defer a.closeProfilePageSession(id)

	log := logger.New("Browser")
	fields := map[string]any{"process": proof, "exit_code": code, "stop_intent": intent, "stop_method": method, "exit_result": outcome, "expected": outcome == "requested_stop", "kernel_binary": m.kernelBinary, "stderr_tail": result.StderrTail}
	if result.Err != nil {
		fields["error"] = result.Err.Error()
	}
	if pid, ok := proof["pid"]; ok {
		fields["pid"] = pid
	} else if pid := m.initialPID(); pid > 0 {
		fields["pid"] = pid
	}
	args := []logger.Field{logger.F("event", "browser.process_exited"), logger.F("critical", true), logger.F("profile_id", id), logger.F("run_id", run)}
	for key, value := range fields {
		args = append(args, logger.F(key, value))
	}
	if crashed {
		log.Error("浏览器进程异常退出", args...)
		a.recordDiagnosticIncident(id, run, "browser.process_exited", fields)
		payload := browserInstanceEventPayload(snapshot, false)
		payload["error"] = snapshot.LastError
		a.emitRuntimeEvent("browser:instance:crashed", payload)
		return
	}
	log.Info("已确认浏览器进程退出", args...)
	a.emitRuntimeEvent("browser:instance:stopped", id)
}
