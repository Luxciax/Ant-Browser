package backend

import (
	"ant-chrome/backend/internal/browser"
	"ant-chrome/backend/internal/config"
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func newExitTestApp(t *testing.T) (*App, *BrowserProfile, *browserProcessMonitor) {
	t.Helper()
	app := NewApp("")
	app.browserMgr = browser.NewManager(config.DefaultConfig(), t.TempDir())
	p := &BrowserProfile{ProfileId: "stub", LastStartAt: "run", Running: true, RuntimeState: browser.RuntimeRunning}
	app.browserMgr.Profiles[p.ProfileId] = p
	monitor := newDetachedBrowserProcessMonitor()
	monitor.runID = p.LastStartAt
	app.browserProcessMonitors[p.ProfileId] = monitor
	ctx, cancel := context.WithCancel(context.Background())
	app.ctx = ctx
	app.runtimeStopped = true
	t.Cleanup(func() { cancel(); app.stopIncidentCollection() })
	return app, p, monitor
}

func TestBrowserExitClassification(t *testing.T) {
	zero, terminated, exception := 0, 1, int(uint32(0x80000003))
	for _, tc := range []struct {
		name, intent string
		code         *int
		want         string
	}{
		{"manual", "manual_stop", &terminated, "requested_stop"},
		{"restart", "user_restart", &terminated, "requested_stop"},
		{"shutdown", "app_shutdown", &terminated, "requested_stop"},
		{"normal", "", &zero, "normal_exit"},
		{"exception", "", &exception, "unexpected_exit"},
		{"unknown", "", nil, "unknown"},
		{"late-stop", "manual_stop", &exception, "unexpected_exit"},
		{"failed-stop", "manual_stop", &exception, "unexpected_exit"},
	} {
		for _, mode := range []string{"managed", "detached"} {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				a, p, m := newExitTestApp(t)
				proof := map[string]any{"state": "exited"}
				if tc.code != nil {
					proof["exit_code"] = uint32(*tc.code)
				}
				if tc.intent != "" {
					a.browserMgr.Mutex.Lock()
					a.requestBrowserStopLocked(p.ProfileId, p, tc.intent, "process_tree")
					a.browserMgr.Mutex.Unlock()
					// A concurrent runtime refresh must not erase explicit intent.
					p.RuntimeState = browser.RuntimeRunning
				}
				if tc.name == "failed-stop" {
					a.markProfileStopFailed(p.ProfileId, errors.New("still running"))
				}
				if tc.name == "late-stop" {
					proof["exited_at_ns"] = m.stopRequestedAt.Add(-time.Second).UnixNano()
				}
				result := detachedExitResult(proof)
				if mode == "managed" {
					m.result = browserProcessExitResult{ExitCode: tc.code, exitedAt: result.exitedAt}
					if tc.code != nil && *tc.code != 0 {
						m.result.Err = errors.New("exit status")
					}
					a.waitBrowserProcess(p.ProfileId, m)
				} else {
					a.finishBrowserExit(p.ProfileId, p.LastStartAt, m, proof, result)
				}
				if p.Running || a.browserProcessMonitors[p.ProfileId] != nil {
					t.Fatal("monitor still active")
				}
				incidents := a.GetBrowserDiagnosticIncidents()
				if tc.want == "unexpected_exit" {
					if p.RuntimeState != browser.RuntimeFailed || !strings.Contains(p.LastError, "0x80000003") || len(incidents) != 1 || incidents[0]["event"] != "browser.process_exited" {
						t.Fatalf("lost crash: %+v %v", p, incidents)
					}
					a.incidentMu.Lock()
					fields := a.incidents[a.incidentOrder[0]].Facts[0]["fields"].(map[string]any)
					a.incidentMu.Unlock()
					if fields["exit_result"] != tc.want || fields["stop_intent"] != "unexpected_exit" || fields["exit_code"] == nil {
						t.Fatal(fields)
					}
				} else if p.RuntimeState != browser.RuntimeStopped || len(incidents) != 0 || (p.RuntimeWarning != "") != (tc.want == "unknown") {
					t.Fatalf("wrong outcome: %+v %v", p, incidents)
				}
			})
		}
	}
}

func TestBrowserExitStopPaths(t *testing.T) {
	original := findBrowserUserDataProcesses
	defer func() { findBrowserUserDataProcesses = original }()
	for _, mode := range []string{"manual", "full", "tray", "app-only"} {
		t.Run(mode, func(t *testing.T) {
			a, p, m := newExitTestApp(t)
			a.ctx = nil // No Wails host or running browser in this unit test.
			want := "app_shutdown"
			if mode == "manual" {
				want = "manual_stop"
			}
			calls := 0
			findBrowserUserDataProcesses = func(string) ([]browserUserDataProcess, error) {
				calls++
				if m.stopIntent != want || m.stopMethod != "process_tree" || p.RuntimeState != browser.RuntimeStopping {
					t.Fatal("stop not registered before cleanup", m.stopIntent, m.stopMethod, p.RuntimeState)
				}
				// Simulate a non-zero exit inside the stop transaction.
				proof := map[string]any{"state": "exited", "exit_code": uint32(1)}
				a.finishBrowserExit(p.ProfileId, p.LastStartAt, m, proof, detachedExitResult(proof))
				return nil, nil
			}
			switch mode {
			case "manual":
				if _, err := a.BrowserInstanceStop(p.ProfileId); err != nil {
					t.Fatal(err)
				}
			case "full":
				a.stopRuntimeServices()
			case "tray":
				a.ForceQuit()
			case "app-only":
				a.QuitAppOnly()
				a.stopAppOnlyRuntimeServices()
				if !p.Running || m.stopIntent != "" || calls != 0 {
					t.Fatal("app-only stopped the browser")
				}
				return
			}
			if calls != 1 || p.RuntimeState != browser.RuntimeStopped || a.browserProcessMonitors[p.ProfileId] != nil || len(a.GetBrowserDiagnosticIncidents()) != 0 {
				t.Fatalf("incorrect cleanup: %d %+v", calls, p)
			}
		})
	}
}
