package demo_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"project-sentinel/internal/app"
	"project-sentinel/internal/config"
	"project-sentinel/internal/core"
	"project-sentinel/internal/demo"
	"project-sentinel/internal/httpapi"
	"project-sentinel/internal/learning"
)

func TestSeedClinicDeterminismAndScenarioContent(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "clinic.db")

	if err := demo.SeedClinic(ctx, path, now); err != nil {
		t.Fatalf("SeedClinic failed: %v", err)
	}

	// Refuses existing path
	if err := demo.SeedClinic(ctx, path, now); err == nil {
		t.Fatal("expected error on existing path")
	}

	cfg := demo.SafeConfig(config.Config{Port: 8080}, path)
	a, err := app.New(cfg)
	if err != nil {
		t.Fatalf("app.New failed: %v", err)
	}
	defer a.Close()

	// Check devices
	devices, err := a.ObservationStore().ListDevices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 9 {
		t.Fatalf("expected 9 devices, got %d", len(devices))
	}

	// Check learning state & identities
	state, err := a.Learning().Status(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Identities) != 9 {
		t.Fatalf("expected 9 identities, got %d", len(state.Identities))
	}

	examPC, ok := state.Identities["10.77.0.10"]
	if !ok || examPC.Name != "ExamRoom1-PC" {
		t.Fatalf("expected ExamRoom1-PC identity, got %+v", examPC)
	}

	// Check baselines
	examBaseline, err := a.BaselineStore().GetCurrent(ctx, "10.77.0.10")
	if err != nil {
		t.Fatalf("failed to get ExamRoom1-PC baseline: %v", err)
	}
	if examBaseline.NormalVolume.Max != 1500 || examBaseline.P95Bytes != 1200 {
		t.Fatalf("unexpected volume baseline: %+v", examBaseline)
	}
	if len(examBaseline.NormalActivity) == 0 || examBaseline.NormalActivity[0].Start != 8*time.Hour {
		t.Fatalf("unexpected daytime schedule: %+v", examBaseline.NormalActivity)
	}

	// Check findings
	findings, err := a.ChangeStore().List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) == 0 {
		t.Fatal("expected findings to be seeded")
	}

	// Verify the central clinic story finding exists:
	// ExamRoom1-PC (10.77.0.10) with backup-vault.healthbackup.test and volume spike
	var centralFinding *core.BehavioralChange
	for i := range findings {
		f := &findings[i]
		if f.DeviceID == "10.77.0.10" && strings.Contains(f.Notes, "EHR cloud vendor") {
			centralFinding = f
			break
		}
	}
	if centralFinding == nil {
		t.Fatal("central clinic demo finding on 10.77.0.10 not found")
	}
	if centralFinding.Status != core.StatusReviewing {
		t.Fatalf("expected central finding to be in reviewing status, got %s", centralFinding.Status)
	}
	if centralFinding.Risk != core.RiskHigh {
		t.Fatalf("expected central finding risk to be high, got %s", centralFinding.Risk)
	}
	if centralFinding.ReviewedBy != "Alex (Clinic IT Admin)" {
		t.Fatalf("expected reviewed by Alex, got %s", centralFinding.ReviewedBy)
	}

	// Verify drift proposal for 10.77.0.10
	if len(state.Drift) == 0 {
		t.Fatal("expected drift proposal")
	}
	var drift *learning.DriftProposal
	for _, d := range state.Drift {
		if d.DeviceID == "10.77.0.10" {
			drift = &d
			break
		}
	}
	if drift == nil || drift.ID != "baseline-v2-examroom1" {
		t.Fatalf("expected baseline-v2-examroom1 drift proposal, got %+v", state.Drift)
	}

	// Verify HTTP API integration
	server, err := httpapi.New(8080, time.Second, nil)
	if err != nil {
		t.Fatal(err)
	}
	server.RegisterHealth(a, "demo-clinic")
	server.RegisterDevices(a.ObservationStore(), a.ChangeStore(), a.Learning())
	server.RegisterChanges(a.ChangeStore())
	server.RegisterReports(a.ObservationStore(), a.BaselineStore(), a.ChangeStore(), a.Learning())
	server.RegisterOverview(a.ObservationStore(), a.BaselineStore(), a.ChangeStore())

	period := url.Values{
		"start": {now.Add(-24 * time.Hour).Format(time.RFC3339)},
		"end":   {now.Add(time.Second).Format(time.RFC3339)},
	}

	get := func(route string) []byte {
		w := httptest.NewRecorder()
		server.Handler().ServeHTTP(w, httptest.NewRequest("GET", route, nil))
		if w.Code != 200 {
			t.Fatalf("%s returned %d: %s", route, w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}

	// Check device inventory API
	var devResp []httpapi.DeviceResponse
	if err := json.Unmarshal(get("/api/devices"), &devResp); err != nil {
		t.Fatal(err)
	}
	foundExamPC := false
	for _, d := range devResp {
		if d.DeviceID == "10.77.0.10" && d.Name == "ExamRoom1-PC" {
			foundExamPC = true
			if d.Identification == nil || d.Identification.Group != "Computers" {
				t.Fatalf("unexpected classification: %+v", d.Identification)
			}
		}
	}
	if !foundExamPC {
		t.Fatal("ExamRoom1-PC not returned in /api/devices")
	}

	// Check HTML audit report summary
	html := string(get("/api/reports/summary?findings=all&format=html&" + period.Encode()))
	if !strings.Contains(html, "10.77.0.10") || !strings.Contains(html, "Alex (Clinic IT Admin)") {
		t.Fatal("HTML audit report missing central clinic finding details")
	}
}

func TestNewClinicPathCreatesFreshIsolatedDatabase(t *testing.T) {
	p1, err := demo.NewClinicPath()
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(filepath.Dir(p1))

	p2, err := demo.NewClinicPath()
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(filepath.Dir(p2))

	if p1 == p2 {
		t.Fatalf("expected unique paths, got %s and %s", p1, p2)
	}
	if !strings.Contains(p1, "demo-clinic-") {
		t.Fatalf("expected demo-clinic- in path %s", p1)
	}
}
