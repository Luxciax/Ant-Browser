package backend

import (
	"ant-chrome/backend/internal/logger"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestIncidentPersistenceRoundTripPreservesTimeAndHistoricalTimeline(t *testing.T) {
	root := t.TempDir()
	app := NewApp(root)
	id := "incident-20261014T100000.000000000-1"
	started := time.Date(2026, 10, 14, 10, 0, 0, 0, time.UTC)
	app.incidents = map[string]*diagnosticIncident{id: {ID: id, ProfileID: "historical-profile", RunID: "historical-run", Event: "renderer.crashed", Started: started, Updated: started, Status: "complete", Coverage: map[string]string{"cause": "unknown"}, Facts: []map[string]interface{}{{"authorization": "fake-private-token"}}, Timeline: []logger.MemoryLogEntry{{Time: started.Format(time.RFC3339Nano), Level: "ERROR", Message: "historical-fault", Fields: map[string]interface{}{"event_id": "historical-only"}}}}}
	app.incidentOrder = []string{id}
	app.refreshAndPersistIncident(id, "")
	raw, err := os.ReadFile(filepath.Join(app.incidentDir(), id+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "fake-private-token") {
		t.Fatal("secret persisted")
	}
	var saved diagnosticIncident
	if err = json.Unmarshal(raw, &saved); err != nil || !saved.Started.Equal(started) {
		t.Fatal("invalid timestamp", err, string(raw))
	}
	restored := NewApp(root)
	list := restored.GetBrowserDiagnosticIncidents()
	if len(list) != 1 {
		t.Fatal(list)
	}
	report, err := restored.incidentReport(id)
	if err != nil {
		t.Fatal(err)
	}
	rows := report["timeline"].([]interface{})
	if len(rows) != 1 || rows[0].(map[string]interface{})["message"] != "historical-fault" {
		t.Fatal("historical timeline erased", report)
	}
	if len(restored.GetBrowserDiagnosticRunLogs("historical-profile", "historical-run")) != 1 {
		t.Fatal("run retrieval missed saved fault")
	}
}

func TestIncidentDiskFailureDoesNotPreventMemoryExport(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "data"), []byte("occupied"), 0600); err != nil {
		t.Fatal(err)
	}
	app := NewApp(root)
	id := "incident-disk-failure"
	app.incidents = map[string]*diagnosticIncident{id: {ID: id, ProfileID: "disk-test", RunID: "disk-run", Started: time.Now(), Coverage: map[string]string{}, Timeline: []logger.MemoryLogEntry{}}}
	app.incidentOrder = []string{id}
	app.incidentLoaded = true
	report, err := app.incidentReport(id)
	if err != nil {
		t.Fatal(err)
	}
	if report["coverage"].(map[string]interface{})["persistence"] == nil {
		t.Fatal("disk failure not explicit", report)
	}
}

func TestIncidentLoadRejectsUntrustedIdentityAndRotationKeepsOtherFiles(t *testing.T) {
	root := t.TempDir()
	a := NewApp(root)
	dir := a.incidentDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	alien := filepath.Join(dir, "incident-user-asset.json")
	if err := os.WriteFile(alien, []byte("{\"producer\":\"other-tool\"}"), 0600); err != nil {
		t.Fatal(err)
	}
	malicious := map[string]interface{}{"producer": incidentProducer, "incident_id": "incident-../../outside", "occurred_at": time.Now().Format(time.RFC3339Nano)}
	raw, _ := json.Marshal(malicious)
	os.WriteFile(filepath.Join(dir, "incident-malicious.json"), raw, 0600)
	if len(a.GetBrowserDiagnosticIncidents()) != 0 {
		t.Fatal("accepted mismatched or escaping identity")
	}
	a.trimIncidentFiles(dir)
	if _, err := os.Stat(alien); err != nil {
		t.Fatal("unrelated user file removed", err)
	}
}

func readIncidentFile(t *testing.T, a *App, id string) diagnosticIncident {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(a.incidentDir(), id+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var saved diagnosticIncident
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	return saved
}

func TestIncidentCollectionWindow(t *testing.T) {
	for _, mode := range []string{"complete", "cancel", "shutdown"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			synctest.Test(t, func(t *testing.T) {
				a := NewApp(root)
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				a.ctx = ctx
				id := a.recordDiagnosticIncident("window-"+mode, "run", "browser.process_exited", map[string]any{"exit_code": 23})
				synctest.Wait()
				initial := readIncidentFile(t, a, id)
				if initial.Status != "collecting" || len(initial.Facts) != 1 || a.GetBrowserDiagnosticIncidents()[0]["status"] != "collecting" {
					t.Fatalf("initial state %+v", initial)
				}
				a.incidentMu.Lock()
				a.incidents[id].Timeline = append(a.incidents[id].Timeline, logger.MemoryLogEntry{Message: "before shutdown", Time: time.Now().Format(time.RFC3339Nano)})
				a.incidentMu.Unlock()
				time.Sleep(29 * time.Second)
				if a.GetBrowserDiagnosticIncidents()[0]["status"] != "collecting" {
					t.Fatal("follow-up finished early")
				}
				want := "interrupted"
				switch mode {
				case "complete":
					time.Sleep(time.Second)
					want = "complete"
				case "cancel":
					cancel()
				case "shutdown":
					a.stopIncidentCollection()
				}
				a.incidentWorkers.Wait()
				saved := readIncidentFile(t, a, id)
				// A configured logger can also contribute incident.opened to the timeline.
				markerCount := 0
				for _, entry := range saved.Timeline {
					if entry.Message == "before shutdown" {
						markerCount++
					}
				}
				if saved.Status != want || saved.ID != initial.ID || !saved.Started.Equal(initial.Started) || len(saved.Facts) != 1 || saved.Facts[0]["fields"].(map[string]any)["exit_code"] != float64(23) || saved.Snapshot["run_id"] != "run" || markerCount != 1 {
					t.Fatalf("final evidence: %+v", saved)
				}
				if want == "interrupted" && !strings.Contains(saved.Coverage["collection"], "cancel") {
					t.Fatal("missing cancellation reason", saved.Coverage)
				}
			})
		})
	}
}

func TestIncidentCollectionRecovery(t *testing.T) {
	root := t.TempDir()
	a := NewApp(root)
	id := "incident-prior"
	at := time.Now()
	a.incidents = map[string]*diagnosticIncident{id: {ID: id, Status: "collecting", Started: at, Event: "browser.process_exited", ProfileID: "old", RunID: "run", Facts: []map[string]any{{"event": "first"}}, Snapshot: map[string]any{"pid": 42}, Timeline: []logger.MemoryLogEntry{{Message: "prior evidence"}}}}
	a.refreshAndPersistIncident(id, "")
	restored := NewApp(root)
	defer restored.stopIncidentCollection()
	list := restored.GetBrowserDiagnosticIncidents()
	if len(list) != 1 || list[0]["status"] != "interrupted" {
		t.Fatal(list)
	}
	saved := readIncidentFile(t, restored, id)
	if saved.Status != "interrupted" || !strings.Contains(saved.Coverage["collection"], "previous session") || !saved.Started.Equal(at) || saved.Snapshot["pid"] != float64(42) || len(saved.Facts) != 1 || saved.Facts[0]["event"] != "first" || len(saved.Timeline) != 1 || saved.Timeline[0].Message != "prior evidence" {
		t.Fatalf("lost prior evidence: %+v", saved)
	}
	report, err := restored.GetBrowserDiagnosticIncident(id)
	if err != nil || report["status"] != "interrupted" {
		t.Fatal(report, err)
	}
	if next := restored.recordDiagnosticIncident("old", "run", "new-event", nil); next == id {
		t.Fatal("merged current event into interrupted incident")
	}
}
