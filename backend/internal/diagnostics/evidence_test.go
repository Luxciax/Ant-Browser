package diagnostics

import (
	"encoding/json"
	"testing"
	"time"
)

func TestUnverifiedInspectorCrashDoesNotStartRecovery(t *testing.T) {
	sessions := map[string]*session{"s": {TargetID: "page", TargetType: "page", Requests: map[string]request{}}}
	var events []Event
	emit := func(e Event) { events = append(events, e) }
	handleEvent(message{Method: "Inspector.targetCrashed", SessionID: "s", Params: json.RawMessage(`{}`)}, sessions, emit, time.Now())
	if len(events) != 1 || events[0].Name != "renderer.inspector_crashed" || events[0].Level != "WARN" || events[0].Fields["verified_crash"] != false || events[0].Fields["error_code"] != nil || events[0].Fields["status"] != nil || events[0].Fields["source_event"] != "Inspector.targetCrashed" {
		t.Fatalf("invented crash evidence: %#v", events)
	}
	handleEvent(message{Method: "Page.frameStoppedLoading", SessionID: "s", Params: json.RawMessage(`{}`)}, sessions, emit, time.Now())
	if len(events) != 2 || events[1].Name != "page.lifecycle" {
		t.Fatalf("spurious resumption: %#v", events)
	}
}

func TestTimingUnavailableIsNotZeroAndCancellationIsInformational(t *testing.T) {
	timing := networkTimingEvidence(map[string]float64{"dnsStart": -1, "dnsEnd": -1, "sslStart": 2, "sslEnd": 12})
	if timing["dns_ms"] != nil || timing["tls_ms"] != float64(10) {
		t.Fatal(timing)
	}
	var got Event
	handleEvent(message{Method: "Network.loadingFailed", SessionID: "s", Params: json.RawMessage(`{"requestId":"r","canceled":true,"errorText":"net::ERR_ABORTED"}`)}, map[string]*session{"s": {TargetID: "page", Requests: map[string]request{}}}, func(e Event) { got = e }, time.Now())
	if got.Level != "INFO" || got.Fields["canceled"] != true {
		t.Fatal(got)
	}
}

func TestVerifiedCrashResumesOnlyOnMainFrame(t *testing.T) {
	for _, tc := range []struct{ source, params string }{
		{"Target.targetCrashed", `{"targetId":"p"}`},
		{"Inspector.targetCrashed", `{"status":"crashed"}`},
		{"Inspector.targetCrashed", `{"errorCode":0}`},
	} {
		s := &session{TargetID: "p", TargetType: "page"}
		sessions := map[string]*session{"s": s}
		send := func(method, params string) Event {
			var e Event
			handleEvent(message{Method: method, SessionID: "s", Params: json.RawMessage(params)}, sessions, func(got Event) { e = got }, time.Now())
			return e
		}
		send("Page.frameNavigated", `{"frame":{"id":"top"}}`)
		send("Page.frameNavigated", `{"frame":{"id":"child","parentId":"top"}}`)
		if e := send(tc.source, tc.params); e.Name != "renderer.crashed" || e.Level != "ERROR" || !s.Crashed || e.Fields["verified_crash"] != true {
			t.Fatalf("missed verified crash: %+v", e)
		}
		send("Inspector.targetCrashed", "{}")
		if e := send("Page.frameStoppedLoading", `{"frameId":"child"}`); e.Name != "page.lifecycle" || !s.Crashed {
			t.Fatalf("child cleared crash: %+v", e)
		}
		if e := send("Page.frameStoppedLoading", `{"frameId":"top"}`); e.Name != "renderer.target_resumed" || s.Crashed {
			t.Fatalf("main frame failed to resume: %+v", e)
		}
		for _, params := range []string{"{}", `{"frameId":"unknown"}`} {
			send(tc.source, tc.params)
			if e := send("Page.frameStoppedLoading", params); e.Name != "renderer.target_resumed" {
				t.Fatalf("missing fallback for %s", params)
			}
			s.MainFrameID = ""
		}
	}
}

func TestNetworkCDPAndDispatchDurations(t *testing.T) {
	sessions := map[string]*session{"s": {TargetID: "p", Requests: map[string]request{}}}
	start := time.Now()
	var events []Event
	send := func(method, params string, ms int) {
		handleEvent(message{Method: method, SessionID: "s", Params: json.RawMessage(params)}, sessions, func(e Event) { events = append(events, e) }, start.Add(time.Duration(ms)*time.Millisecond))
	}
	send("Network.requestWillBeSent", `{"requestId":"r","timestamp":10.2,"request":{"url":"https://example.com"}}`, 0)
	send("Network.responseReceived", `{"requestId":"r","timestamp":10.45,"response":{"status":404}}`, 310)
	send("Network.loadingFailed", `{"requestId":"r","timestamp":10.7}`, 480)
	if len(events) != 2 {
		t.Fatalf("expected response and failure, got %+v", events)
	}
	for i, want := range []struct {
		name              string
		local, cdp, delay int64
	}{{"network.response", 310, 250, 60}, {"network.failed", 480, 500, -20}} {
		e := events[i]
		if e.Name != want.name || e.Fields["duration_ms"] != want.local || e.Fields["cdp_duration_ms"] != want.cdp || e.Fields["event_dispatch_delay_ms"] != want.delay {
			t.Fatalf("incorrect durations: %+v", e)
		}
	}
	send("Network.requestWillBeSent", `{"requestId":"r","timestamp":20,"request":{"url":"https://example.com"}}`, 500)
	send("Network.responseReceived", `{"requestId":"r","response":{"status":404}}`, 600)
	send("Network.loadingFailed", `{"requestId":"r","timestamp":19}`, 700)
	if len(events) != 4 {
		t.Fatalf("missing events without valid timing: %+v", events)
	}
	for _, e := range events[2:] {
		if e.Fields["cdp_duration_ms"] != nil || e.Fields["event_dispatch_delay_ms"] != nil {
			t.Fatalf("invented timing: %+v", e)
		}
	}
}
