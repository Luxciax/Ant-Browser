package backend

import (
	"ant-chrome/backend/internal/config"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestBrowserSettingsDiagnosticsMode(t *testing.T) {
	app := NewApp(t.TempDir())
	app.config = config.DefaultConfig()
	app.config.Browser.DiagnosticsMode = "invalid"
	if got := app.GetBrowserSettings().DiagnosticsMode; got != "light" {
		t.Fatalf("invalid mode returned as %q", got)
	}
	for _, tc := range []struct{ input, want string }{{" FULL ", "full"}, {"", "full"}, {"off", "off"}, {"", "off"}, {"future", "light"}} {
		settings := app.GetBrowserSettings()
		settings.DiagnosticsMode = tc.input
		if err := app.SaveBrowserSettings(settings); err != nil {
			t.Fatal(err)
		}
		path := app.resolveAppPath("config.yaml")
		raw, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(raw), "diagnostics_mode:") {
			t.Fatalf("missing YAML diagnostics_mode, read error %v", err)
		}
		cfg, err := config.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(app.GetBrowserSettings())
		if err != nil || !strings.Contains(string(encoded), `"diagnosticsMode":"`+tc.want+`"`) || cfg.Browser.DiagnosticsMode != tc.want {
			t.Fatalf("input %q, persisted %q, expected %q in YAML and JSON", tc.input, cfg.Browser.DiagnosticsMode, tc.want)
		}
	}
}

func TestBrowserDiagnosticsOffCancelsExistingObserver(t *testing.T) {
	app := NewApp(t.TempDir())
	app.ctx = context.Background()
	app.config = config.DefaultConfig()
	app.config.Browser.DiagnosticsMode = " OFF "
	ctx, cancel := context.WithCancel(app.ctx)
	defer cancel()
	app.browserDiagnostics = map[string]context.CancelFunc{"p": cancel}
	app.startBrowserDiagnosticsLocked(&BrowserProfile{ProfileId: "p", DebugPort: 1})
	if ctx.Err() == nil || len(app.browserDiagnostics) != 0 {
		t.Fatal("off must cancel the old observer without starting another")
	}
}
