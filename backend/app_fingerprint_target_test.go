package backend

import (
	"ant-chrome/backend/internal/browser"
	"ant-chrome/backend/internal/config"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestFingerprintTargetIsolation(t *testing.T) {
	for _, scenario := range []string{"normal", "reordered", "timeout", "attach-error", "cookies"} {
		t.Run(scenario, func(t *testing.T) {
			var mu sync.Mutex
			var calls []string
			users := []string{"user-a", "user-b"}
			if scenario != "normal" {
				slices.Reverse(users)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				base := "ws://" + r.Host
				switch r.URL.Path {
				case "/json/version":
					json.NewEncoder(w).Encode(cdpBrowserVersion{WebSocketDebuggerUrl: base + "/browser"})
					return
				case "/json", "/json/list":
					t.Error("self-check enumerated user tabs")
					var tabs []cdpTarget
					for _, id := range users {
						tabs = append(tabs, cdpTarget{ID: id, Type: "page", WebSocketDebuggerUrl: base + "/" + id})
					}
					json.NewEncoder(w).Encode(tabs)
					return
				case "/browser":
				default:
					t.Errorf("accessed user target %s", r.URL.Path)
					http.NotFound(w, r)
					return
				}
				upgrader := websocket.Upgrader{}
				conn, err := upgrader.Upgrade(w, r, nil)
				if err != nil {
					t.Error(err)
					return
				}
				defer conn.Close()
				for {
					var m cdpMessage
					if conn.ReadJSON(&m) != nil {
						return
					}
					mu.Lock()
					calls = append(calls, m.Method)
					mu.Unlock()
					result := map[string]any{}
					switch m.Method {
					case "Target.createTarget":
						if m.Params["url"] != "about:blank" || m.Params["background"] != true {
							t.Error("unexpected target", m)
						}
						result["targetId"] = "owned"
					case "Target.attachToTarget":
						if m.Params["targetId"] != "owned" || m.Params["flatten"] != true {
							t.Error("wrong attachment", m)
						}
						if scenario == "attach-error" {
							conn.WriteJSON(map[string]any{"id": m.Id, "error": map[string]any{"message": "attach failed"}})
							continue
						}
						conn.WriteJSON(map[string]any{"method": "Target.attachedToTarget"})
						result["sessionId"] = "owned-session"
					case "Runtime.evaluate":
						if m.SessionID != "owned-session" {
							t.Error("unsafe eval session", m.SessionID)
						}
						if scenario == "timeout" {
							continue
						}
						result["result"] = map[string]any{"value": "{}"}
					case "Target.closeTarget":
						if m.Params["targetId"] != "owned" {
							t.Error("closed user tab", m)
						}
						result["success"] = true
					case "Storage.getCookies":
						result["cookies"] = []CookieInfo{{Name: "test"}}
					case "Storage.clearCookies":
					default:
						t.Errorf("unexpected command %s", m.Method)
					}
					if m.Method != "Runtime.evaluate" && m.SessionID != "" {
						t.Error("expected browser-level command", m.Method)
					}
					conn.WriteJSON(map[string]any{"id": m.Id, "result": result, "sessionId": m.SessionID})
				}
			}))
			defer server.Close()
			port := server.Listener.Addr().(*net.TCPAddr).Port
			want := []string{"Target.createTarget", "Target.attachToTarget", "Runtime.evaluate", "Target.closeTarget"}
			switch scenario {
			case "timeout":
				_, err := evaluateInCheckTarget(port, map[string]any{"expression": "1"}, 50*time.Millisecond)
				var timeout net.Error
				if !errors.As(err, &timeout) || !timeout.Timeout() {
					t.Fatalf("expected timeout, got %v", err)
				}
			case "attach-error":
				_, err := evaluateBrowserFingerprintRuntime(port)
				if err == nil || !strings.Contains(err.Error(), "attach failed") {
					t.Fatalf("attach error: %v", err)
				}
				want = []string{"Target.createTarget", "Target.attachToTarget", "Target.closeTarget"}
			case "cookies":
				app := NewApp(t.TempDir())
				app.browserMgr = browser.NewManager(config.DefaultConfig(), app.appRoot)
				app.browserMgr.Profiles["p"] = &BrowserProfile{ProfileId: "p", Running: true, RuntimeState: browser.RuntimeRunning, DebugReady: true, DebugPort: port}
				cookies, err := app.BrowserGetCookies("p")
				if err != nil || len(cookies) != 1 || cookies[0].Name != "test" {
					t.Fatalf("cookies: %v %v", cookies, err)
				}
				if err := app.BrowserClearCookies("p"); err != nil {
					t.Fatal(err)
				}
				want = []string{"Storage.getCookies", "Storage.clearCookies"}
			default:
				if _, err := evaluateBrowserFingerprintRuntime(port); err != nil {
					t.Fatal(err)
				}
			}
			mu.Lock()
			defer mu.Unlock()
			if !slices.Equal(calls, want) {
				t.Fatalf("commands %v, want %v", calls, want)
			}
		})
	}
}

func TestFingerprintTargetLightStart(t *testing.T) {
	page := fingerprintCheckPageFileURL("C:/root/data/fingerprint-check/p/index.html", "p", true)
	launch, deferred, _ := buildBrowserLaunchTargets([]string{page}, nil, true, false, true)
	if !slices.Equal(launch, []string{page}) || len(deferred) != 0 {
		t.Fatalf("unsafe deferred navigation: %v %v", launch, deferred)
	}
}
