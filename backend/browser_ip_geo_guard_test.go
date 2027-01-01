package backend

import (
	"ant-chrome/backend/internal/browser"
	"ant-chrome/backend/internal/config"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestResolveIPRegionProfile(t *testing.T) {
	p, err := ResolveIPRegionProfile(map[string]interface{}{
		"ip":          "1.2.3.4",
		"countryCode": "US",
		"timezone":    "America/Los_Angeles",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p.CountryCode != "US" || p.Timezone != "America/Los_Angeles" || p.Locale != "en-US" {
		t.Fatalf("unexpected profile: %+v", p)
	}

	jp, err := ResolveIPRegionProfile(map[string]interface{}{
		"country_code": "jp",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if jp.Timezone != "Asia/Tokyo" || jp.Locale != "ja-JP" {
		t.Fatalf("unexpected JP profile: %+v", jp)
	}

	if _, err := ResolveIPRegionProfile(map[string]interface{}{"ip": "1.2.3.4"}); err == nil {
		t.Fatal("expected error when country and timezone are missing")
	}
}

type mockCDPRecorder struct {
	mu          sync.Mutex
	methods     []string
	params      map[string]map[string]interface{}
	evalTZ      string
	sendPaused  bool
	failedReqID string
}

func startMockCDPServer(t *testing.T, rec *mockCDPRecorder) *httptest.Server {
	t.Helper()
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/json/version" {
			wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/devtools/browser"
			_ = json.NewEncoder(w).Encode(map[string]string{"webSocketDebuggerUrl": wsURL})
			return
		}
		if r.URL.Path == "/devtools/browser" {
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			for {
				var msg struct {
					ID        int64                  `json:"id"`
					Method    string                 `json:"method"`
					SessionID string                 `json:"sessionId"`
					Params    map[string]interface{} `json:"params"`
				}
				if err := conn.ReadJSON(&msg); err != nil {
					return
				}
				rec.mu.Lock()
				rec.methods = append(rec.methods, msg.Method)
				if rec.params == nil {
					rec.params = map[string]map[string]interface{}{}
				}
				rec.params[msg.Method] = msg.Params
				evalTZ := rec.evalTZ
				sendPaused := rec.sendPaused
				if msg.Method == "Fetch.failRequest" {
					if id, ok := msg.Params["requestId"].(string); ok {
						rec.failedReqID = id
					}
				}
				rec.mu.Unlock()

				resp := map[string]interface{}{"id": msg.ID, "result": map[string]interface{}{}}
				if msg.Method == "Runtime.evaluate" && evalTZ != "" {
					resp["result"] = map[string]interface{}{
						"result": map[string]interface{}{"value": evalTZ},
					}
				}
				_ = conn.WriteJSON(resp)

				if msg.Method == "Target.setAutoAttach" {
					_ = conn.WriteJSON(map[string]interface{}{
						"method": "Target.attachedToTarget",
						"params": map[string]interface{}{
							"sessionId":  "sess-1",
							"targetInfo": map[string]interface{}{"type": "page"},
						},
					})
				}
				if msg.Method == "Fetch.enable" && sendPaused {
					_ = conn.WriteJSON(map[string]interface{}{
						"method":    "Fetch.requestPaused",
						"sessionId": "sess-1",
						"params":    map[string]interface{}{"requestId": "req-99"},
					})
				}
			}
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func waitForCondition(t *testing.T, timeout time.Duration, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("timed out waiting for condition")
}

func TestIPGeoGuardAppliesTimezoneAndLocaleOnMatch(t *testing.T) {
	rec := &mockCDPRecorder{evalTZ: "Asia/Tokyo"}
	srv := startMockCDPServer(t, rec)

	prevFetch := ipGeoFetchFunc
	prevCDP := ipGeoCDPBaseURLFunc
	ipGeoFetchFunc = func(context.Context, *App, *BrowserProfile, string) (map[string]interface{}, error) {
		return map[string]interface{}{"ip": "203.0.113.10", "countryCode": "JP", "timezone": "Asia/Tokyo"}, nil
	}
	ipGeoCDPBaseURLFunc = func(int) string { return srv.URL }
	t.Cleanup(func() {
		ipGeoFetchFunc = prevFetch
		ipGeoCDPBaseURLFunc = prevCDP
	})

	app := &App{
		config: config.DefaultConfig(),
		browserMgr: &browser.Manager{
			Profiles: map[string]*browser.Profile{
				"p1": {ProfileId: "p1", ProfileName: "JP"},
			},
		},
	}
	app.startBrowserIPGeoGuard("p1", 9222, "")
	t.Cleanup(func() { app.stopBrowserIPGeoGuard("p1") })

	waitForCondition(t, 2*time.Second, func() bool {
		rec.mu.Lock()
		defer rec.mu.Unlock()
		return rec.params["Emulation.setTimezoneOverride"] != nil &&
			rec.params["Emulation.setLocaleOverride"] != nil &&
			rec.params["Network.setExtraHTTPHeaders"] != nil
	})

	rec.mu.Lock()
	defer rec.mu.Unlock()
	if got := rec.params["Emulation.setTimezoneOverride"]["timezoneId"]; got != "Asia/Tokyo" {
		t.Fatalf("expected Asia/Tokyo timezone override, got %v", got)
	}
	if got := rec.params["Emulation.setLocaleOverride"]["locale"]; got != "ja-JP" {
		t.Fatalf("expected ja-JP locale override, got %v", got)
	}
	if rec.params["Network.emulateNetworkConditions"] != nil {
		t.Fatal("did not expect network blocking on matched IP region")
	}
	if app.browserMgr.Profiles["p1"].IPGeoBlocked {
		t.Fatal("profile should not be marked blocked")
	}
}

func TestIPGeoGuardBlocksNetworkOnDetectionFailure(t *testing.T) {
	rec := &mockCDPRecorder{sendPaused: true}
	srv := startMockCDPServer(t, rec)

	prevFetch := ipGeoFetchFunc
	prevCDP := ipGeoCDPBaseURLFunc
	ipGeoFetchFunc = func(context.Context, *App, *BrowserProfile, string) (map[string]interface{}, error) {
		return nil, fmt.Errorf("proxy timeout")
	}
	ipGeoCDPBaseURLFunc = func(int) string { return srv.URL }
	t.Cleanup(func() {
		ipGeoFetchFunc = prevFetch
		ipGeoCDPBaseURLFunc = prevCDP
	})

	app := &App{
		config: config.DefaultConfig(),
		browserMgr: &browser.Manager{
			Profiles: map[string]*browser.Profile{
				"p2": {ProfileId: "p2", ProfileName: "Fail"},
			},
		},
	}
	app.startBrowserIPGeoGuard("p2", 9223, "")
	t.Cleanup(func() { app.stopBrowserIPGeoGuard("p2") })

	waitForCondition(t, 2*time.Second, func() bool {
		rec.mu.Lock()
		defer rec.mu.Unlock()
		return rec.params["Network.emulateNetworkConditions"] != nil && rec.failedReqID == "req-99"
	})

	rec.mu.Lock()
	offline := rec.params["Network.emulateNetworkConditions"]["offline"]
	rec.mu.Unlock()
	if offline != true {
		t.Fatalf("expected offline=true, got %v", offline)
	}
	app.browserMgr.Mutex.Lock()
	blocked := app.browserMgr.Profiles["p2"].IPGeoBlocked
	warn := app.browserMgr.Profiles["p2"].RuntimeWarning
	app.browserMgr.Mutex.Unlock()
	if !blocked || !strings.Contains(warn, "阻断") {
		t.Fatalf("expected profile blocked with warning, got blocked=%v warn=%q", blocked, warn)
	}
}

func TestIPGeoGuardBlocksNetworkOnTimezoneMismatch(t *testing.T) {
	rec := &mockCDPRecorder{evalTZ: "Asia/Shanghai"}
	srv := startMockCDPServer(t, rec)

	prevFetch := ipGeoFetchFunc
	prevCDP := ipGeoCDPBaseURLFunc
	ipGeoFetchFunc = func(context.Context, *App, *BrowserProfile, string) (map[string]interface{}, error) {
		return map[string]interface{}{"ip": "198.51.100.7", "countryCode": "US", "timezone": "America/Los_Angeles"}, nil
	}
	ipGeoCDPBaseURLFunc = func(int) string { return srv.URL }
	t.Cleanup(func() {
		ipGeoFetchFunc = prevFetch
		ipGeoCDPBaseURLFunc = prevCDP
	})

	app := &App{
		config: config.DefaultConfig(),
		browserMgr: &browser.Manager{
			Profiles: map[string]*browser.Profile{
				"p3": {ProfileId: "p3", ProfileName: "Mismatch"},
			},
		},
	}
	app.startBrowserIPGeoGuard("p3", 9224, "")
	t.Cleanup(func() { app.stopBrowserIPGeoGuard("p3") })

	waitForCondition(t, 2*time.Second, func() bool {
		rec.mu.Lock()
		defer rec.mu.Unlock()
		return rec.params["Network.emulateNetworkConditions"] != nil
	})

	app.browserMgr.Mutex.Lock()
	blocked := app.browserMgr.Profiles["p3"].IPGeoBlocked
	app.browserMgr.Mutex.Unlock()
	if !blocked {
		t.Fatal("expected profile to be blocked on timezone mismatch")
	}
}
