package backend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPhaseFiveProfileImportSafety(t *testing.T) {
	app := NewApp(t.TempDir())
	path := filepath.Join(t.TempDir(), "synthetic.json")
	cases := []struct{ name, raw, message string }{
		{"catalog", `{"templates":[]}`, "研究模板"},
		{"K1", `{"template_id":"synthetic-k","schema_version":1,"screen":{"width":1920}}`, "研究模板"},
		{"M1", `{"schema_version":1,"fixed":{},"field_class":{}}`, "研究模板"},
		{"M2", `{"template_id":"synthetic-m","fixed":{},"special":{}}`, "研究模板"},
		{"invalid-number", `{"hardware_concurrency":1.5}`, "正整数"},
		{"invalid-type", `{"screen":{"width":"1920"}}`, "正整数"},
		{"unknown", `{"unrelated":true}`, "无法识别"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(tc.raw), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := app.importFingerprintProfileFile(path); err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("unexpected result: %v", err)
			}
		})
	}
	if _, err := os.Stat(app.resolveAppPath("data/fingerprint-profiles")); !os.IsNotExist(err) {
		t.Fatalf("rejected input created managed storage: %v", err)
	}
	original := []byte(`{"hardware_concurrency":2,"future":{"option":true}}`)
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	imported, err := app.importFingerprintProfileFile(path)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := os.ReadFile(imported.FilePath)
	if err != nil || string(stored) != string(original) {
		t.Fatalf("saved bytes changed: %v", err)
	}
	repeated, err := app.importFingerprintProfileFile(path)
	if err != nil || repeated.FilePath != imported.FilePath {
		t.Fatalf("repeat import: %v", err)
	}
	damaged := []byte(`{"old":true}`)
	if err := os.WriteFile(imported.FilePath, damaged, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := app.importFingerprintProfileFile(path); err == nil {
		t.Fatal("accepted damaged managed copy")
	}
	stored, err = os.ReadFile(imported.FilePath)
	if err != nil || string(stored) != string(damaged) {
		t.Fatalf("overwrote damaged file: %v", err)
	}
	if _, err := encodeFingerprintProfile(imported.FilePath); err != nil {
		t.Fatalf("legacy reader stopped accepting existing JSON: %v", err)
	}
}

func verifyPhaseFiveLiveReceipt(t *testing.T, app *App, profile *BrowserProfile, capability string) {
	t.Helper()
	app.browserMgr.InitData()
	app.browserMgr.Profiles[profile.ProfileId] = profile
	plan := app.buildLaunchPlanV2(browserStartInput{ProfileID: profile.ProfileId}, &browserStartPlan{
		profile: profile, args: profile.LastLaunchArgs,
	}, len(profile.FingerprintArgs), 0, false)
	app.storeLaunchReceipt(profile.ProfileId, BrowserLaunchReceiptV2{
		Plan: plan, State: "ready", PID: profile.Pid, DebugPort: profile.DebugPort, DebugReady: true,
	})

	assertVerified := func(want bool) {
		t.Helper()
		manifest, err := app.BrowserProfileKernelCapabilityManifest(profile.ProfileId)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range manifest.Capabilities {
			if item.Capability == capability {
				if item.Verified != want {
					t.Fatalf("%s verified = %v, want %v (status %s, warnings %v)", capability, item.Verified, want, item.Status, manifest.Warnings)
				}
				return
			}
		}
		t.Fatalf("missing capability %s", capability)
	}
	assertVerified(false)
	evidence, err := app.BrowserProfileRuntimeVerify(profile.ProfileId)
	if err != nil || evidence.PlanDigest != plan.Digest {
		t.Fatalf("verification missing current receipt: %v", err)
	}
	if field, found := evidenceFieldByCapability(evidence, capability); !found || field.Assertion != "passed" {
		t.Fatalf("missing corresponding runtime assertion: %+v", field)
	}
	assertVerified(true)
	app.updateLaunchReceipt(profile.ProfileId, func(receipt *BrowserLaunchReceiptV2) {
		receipt.Plan.Kernel.BinarySHA256 = "different-binary"
	})
	assertVerified(false)
	app.updateLaunchReceipt(profile.ProfileId, func(receipt *BrowserLaunchReceiptV2) {
		receipt.Plan.Kernel = plan.Kernel
		receipt.Plan.Digest = "different-launch"
	})
	assertVerified(false)
	t.Logf("%s verified on the active process; binary and launch changes invalidate the result", capability)
}
