package config

import "testing"

func TestDiagnosticLoggingMigratesLegacyDefaultsOnce(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ConfigVersion = 2
	cfg.Logging.FileEnabled = false
	cfg.Logging.Format = "text"
	cfg.Logging.Rotation.Enabled = false
	if !MigrateLegacyConfig(cfg) || !cfg.Logging.FileEnabled || cfg.Logging.Format != "json" || !cfg.Logging.Rotation.Enabled {
		t.Fatal("legacy default logs not migrated")
	}
	cfg.Logging.FileEnabled = false
	if MigrateLegacyConfig(cfg) || cfg.Logging.FileEnabled {
		t.Fatal("explicit opt-out was overridden")
	}
}

func TestDiagnosticMigrationPreservesCustomLogSettings(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ConfigVersion = 2
	cfg.Logging.FileEnabled = false
	cfg.Logging.FilePath = "custom.log"
	cfg.Logging.Format = "text"
	MigrateLegacyConfig(cfg)
	if cfg.Logging.FileEnabled || cfg.Logging.FilePath != "custom.log" {
		t.Fatal("custom logging settings changed")
	}
}

func TestBrowserDiagnosticsModeDefaultsAndNormalization(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Browser.DiagnosticsMode != "light" {
		t.Fatalf("default mode = %q", cfg.Browser.DiagnosticsMode)
	}
	for input, want := range map[string]string{"": "light", "unknown": "light", " Light ": "light", " OFF ": "off", "FuLL": "full"} {
		cfg.Browser.DiagnosticsMode = input
		normalizeConfig(cfg)
		if got := cfg.Browser.DiagnosticsMode; got != want || NormalizeBrowserDiagnosticsMode(input) != want {
			t.Errorf("mode %q normalized to %q, want %q", input, got, want)
		}
	}
}
