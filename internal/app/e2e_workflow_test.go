package app_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"project-sentinel/internal/alert"
	"project-sentinel/internal/app"
	"project-sentinel/internal/collect"
	"project-sentinel/internal/config"
	"project-sentinel/internal/core"
	"project-sentinel/internal/httpapi"
	"project-sentinel/internal/learning"
	"project-sentinel/internal/store"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestEndToEndAuthenticatedStreamingWorkflow runs the production application,
// API auth/mutations, packet decoder, scheduler, webhook and report generator.
// Time is replayed; no adapter, user's database or public receiver is involved.
func TestEndToEndAuthenticatedStreamingWorkflow(t *testing.T) {
	began := time.Now()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	root := t.TempDir()
	path := filepath.Join(root, "workflow.db")
	host := "10.8.0.2"
	start := time.Now().UTC().Add(-8 * 24 * time.Hour).Truncate(24 * time.Hour)
	var clock atomic.Value
	clock.Store(start)
	now := func() time.Time { return clock.Load().(time.Time) }
	var received atomic.Int32
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&payload) != nil || payload["changeId"] == nil || payload["risk"] == nil {
			w.WriteHeader(400)
			return
		}
		received.Add(1)
		w.WriteHeader(204)
	}))
	defer receiver.Close()
	reader, writer := io.Pipe()
	defer writer.Close()
	_, scope, _ := net.ParseCIDR("10.8.0.0/24")
	stream, err := collect.NewStreamingPacketCollector(collect.WithStreamingReader(reader), collect.WithStreamingTail(false), collect.WithStreamingInterval(5*time.Millisecond), collect.WithStreamingDeviceMapper(collect.NewLANDeviceMapper([]*net.IPNet{scope})))
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	dispatcher := alert.NewDispatcher(alert.WithSink(alert.NewWebhookSink(receiver.URL)), alert.WithMinRisk(core.RiskMedium), alert.WithNowFunc(now), alert.WithTimeout(30*time.Second))
	a, err := app.New(config.Config{ServiceName: "e2e", Environment: "test", Port: 8080, Timeout: 2 * time.Second, DatabasePath: path, CollectorSource: config.SourceNone, PCAPStream: true, CaptureToken: "capture-test"}, app.WithCollector(stream), app.WithAlertDispatcher(dispatcher), app.WithAnalysisClock(now))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.Learning().SetLANScope([]*net.IPNet{scope})
	server, err := httpapi.New(8080, 2*time.Second, nil)
	if err != nil {
		t.Fatal(err)
	}
	server.SetAuth(httpapi.AuthConfig{Enabled: true, RequireRead: true, Token: "operator-test"})
	server.RegisterLearning(a.Learning(), "capture-test", now)
	server.RegisterChanges(a.ChangeStore())
	server.RegisterTriage(a.ChangeStore())
	server.RegisterBaselines(a.BaselineStore())
	server.RegisterDiagnostics(a)
	server.RegisterReports(a.ObservationStore(), a.BaselineStore(), a.ChangeStore(), a.Learning())
	call := func(method, target string, body any, auth bool) *httptest.ResponseRecorder {
		t.Helper()
		var data []byte
		if body != nil {
			data, _ = json.Marshal(body)
		}
		req := httptest.NewRequest(method, target, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		if auth {
			req.Header.Set("Authorization", "Bearer operator-test")
		}
		req.Header.Set("X-Sentinel-Capture", "capture-test")
		out := httptest.NewRecorder()
		server.Handler().ServeHTTP(out, req)
		return out
	}
	must := func(method, target string, body any) []byte {
		t.Helper()
		out := call(method, target, body, true)
		if out.Code != 200 {
			t.Fatalf("%s %s: %d %s", method, target, out.Code, out.Body.String())
		}
		return out.Body.Bytes()
	}
	if got := call("GET", "/api/live/learning", nil, false).Code; got != 401 {
		t.Fatalf("read auth bypassed: %d", got)
	}
	if got := call("POST", "/api/live/learning/start", map[string]string{"mode": "standard"}, false).Code; got != 401 {
		t.Fatalf("write auth bypassed: %d", got)
	}
	if err = a.Run(ctx, io.Discard); err != nil {
		t.Fatal(err)
	}
	header := make([]byte, 24)
	binary.LittleEndian.PutUint32(header, 0xa1b2c3d4)
	binary.LittleEndian.PutUint16(header[4:], 2)
	binary.LittleEndian.PutUint16(header[6:], 4)
	binary.LittleEndian.PutUint32(header[16:], 65535)
	binary.LittleEndian.PutUint32(header[20:], 12)
	if _, err = writer.Write(header); err != nil {
		t.Fatal(err)
	}
	heartbeat := func(from, to time.Time) {
		t.Helper()
		for at := from; !at.After(to); at = at.Add(5 * time.Second) {
			if err = a.Learning().Heartbeat(ctx, "e2e-stream", at); err != nil {
				t.Fatal(err)
			}
		}
	}
	must("POST", "/api/live/learning/heartbeat", map[string]string{"runId": "e2e-stream"})
	must("POST", "/api/live/learning/start", map[string]string{"mode": "standard"})
	feed := func(times []time.Time, peer string, payload int) {
		t.Helper()
		for _, at := range times {
			packet := e2ePacket(at, host, peer, payload)
			if _, err = writer.Write(packet); err != nil {
				t.Fatal(err)
			}
		}
	}
	var times []time.Time
	for i := 0; i < 31; i++ {
		times = append(times, start.Add(time.Duration(i)*time.Minute+time.Second))
	}
	feed(times, "203.0.113.10", 0)
	waitIngest := func(expected int) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			_, err = a.Ingest(ctx)
			if err != nil && !strings.Contains(err.Error(), "no observations") {
				t.Fatal(err)
			}
			items, _ := a.ObservationStore().ListObservations(ctx, host, start, start.Add(6*time.Hour))
			if len(items) >= expected {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("streaming ingestion did not reach expected records")
	}
	waitIngest(31)
	approved := start.Add(31*time.Minute + 10*time.Second)
	heartbeat(start.Add(5*time.Second), approved)
	clock.Store(approved)
	must("POST", "/api/live/learning/review", map[string]string{})
	var candidates learning.Status
	if err = json.Unmarshal(must("GET", "/api/live/learning", nil), &candidates); err != nil || len(candidates.Profiles) != 1 || !candidates.Profiles[0].Eligible {
		t.Fatalf("candidate API failed: %+v %v", candidates, err)
	}
	must("POST", "/api/live/learning/approve", map[string]string{"deviceId": host})
	baseline, _ := a.BaselineStore().GetCurrent(ctx, host)
	times = nil
	for i := 0; i < 180; i++ {
		times = append(times, start.Add(time.Hour+time.Duration(i)*time.Minute+time.Second))
	}
	feed(times, "203.0.113.20", 160)
	driftAt := start.Add(4*time.Hour + 20*time.Second)
	heartbeat(approved.Add(5*time.Second), driftAt)
	clock.Store(driftAt)
	scheduledCtx, stop := context.WithCancel(ctx)
	done, err := a.StartScheduledAnalysis(scheduledCtx, 20*time.Millisecond, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(15 * time.Second)
	var findings []core.BehavioralChange
	for time.Now().Before(deadline) {
		findings, _ = a.ChangeStore().List(ctx)
		persistedDelivery := false
		for _, finding := range findings {
			persistedDelivery = persistedDelivery || finding.NotificationStatus == core.NotificationDelivered
		}
		if persistedDelivery && len(findings) >= 2 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	stop()
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	if len(findings) < 2 || received.Load() == 0 {
		t.Fatalf("scheduler/delivery failed: %d findings %d requests", len(findings), received.Load())
	}
	var reviewed core.BehavioralChange
	for _, f := range findings {
		if f.RiskAssessment == nil || len(f.Evidence) == 0 || f.DetectedBaseline == nil || f.DetectedBaseline.Version != baseline.Version {
			t.Fatalf("missing evidence: %+v", f)
		}
		if strings.HasPrefix(f.ID, "new-destination-") && f.Risk != core.RiskLow {
			t.Fatalf("isolated destination novelty must remain low: %+v", f)
		}
		if strings.HasPrefix(f.ID, "volume-spike-") && f.Risk != core.RiskMedium {
			t.Fatalf("this controlled volume excursion must be medium: %+v", f)
		}
		if f.Risk == core.RiskMedium && f.NotificationStatus == core.NotificationDelivered {
			reviewed = f
		}
	}
	if reviewed.ID == "" {
		t.Fatal("no eligible delivered medium finding")
	}
	note := "Reviewed full authenticated streaming workflow"
	must("PATCH", "/api/changes/"+url.PathEscape(reviewed.ID), map[string]string{"status": "explained", "notes": note})
	if err = a.Learning().AnalyzeDrift(ctx, driftAt); err != nil {
		t.Fatal(err)
	}
	var state learning.Status
	_ = json.Unmarshal(must("GET", "/api/live/learning", nil), &state)
	if len(state.Drift) != 1 {
		t.Fatalf("missing drift proposal: %+v", state.Drift)
	}
	must("POST", "/api/live/learning/drift-approve", map[string]string{"target": state.Drift[0].ID})
	replacement, _ := a.BaselineStore().GetCurrent(ctx, host)
	if replacement.Version == baseline.Version {
		t.Fatal("replacement not approved")
	}
	target := "/api/reports/summary?format=html&findings=all&start=" + url.QueryEscape(start.Format(time.RFC3339)) + "&end=" + url.QueryEscape(start.Add(5*time.Hour).Format(time.RFC3339))
	html := string(must("GET", target, nil))
	for _, text := range []string{note, baseline.Version, replacement.Version, "behavioral-risk-v1", "delivered"} {
		if !strings.Contains(html, text) {
			t.Fatalf("HTML omitted %s", text)
		}
	}
	var metrics struct {
		Dispatcher struct {
			Delivered int `json:"webhookDelivered"`
		}
	}
	_ = json.Unmarshal(must("GET", "/api/health/diagnostics", nil), &metrics)
	if metrics.Dispatcher.Delivered != int(received.Load()) {
		t.Fatal("delivery counters differ from receiver")
	}
	// Exercise the real pruning executable, against this disposable database only.
	for _, apply := range []bool{false, true} {
		args := []string{"run", "../../cmd/sentinel-prune", "-database", path, "-days", "1"}
		if apply {
			args = append(args, "-apply")
		}
		cmd := exec.CommandContext(ctx, "go", args...)
		cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("prune CLI: %v %s", err, out)
		}
		var result store.PruneResult
		if err = json.Unmarshal(out, &result); err != nil || result.Eligible == 0 || result.DryRun == apply || (apply && result.Deleted == 0) {
			t.Fatalf("prune result: %s %v", out, err)
		}
	}
	saved, _ := a.ChangeStore().Get(ctx, reviewed.ID)
	current, _ := a.BaselineStore().GetCurrent(ctx, host)
	if saved.Notes != note || saved.DetectedBaseline.Version != baseline.Version || current.Version != replacement.Version {
		t.Fatal("pruning altered review/baseline history")
	}
	if !strings.Contains(string(must("GET", target, nil)), note) {
		t.Fatal("pruning removed audit annotation")
	}
	if elapsed := time.Since(began); elapsed > 60*time.Second {
		t.Fatalf("workflow exceeded 60 seconds: %s", elapsed)
	}
	t.Logf("full workflow: %d findings, %d delivered, %s", len(findings), received.Load(), time.Since(began))
}
func e2ePacket(at time.Time, host, peer string, payload int) []byte {
	packet := make([]byte, 40+payload)
	packet[0] = 0x45
	binary.BigEndian.PutUint16(packet[2:], uint16(len(packet)))
	packet[8] = 64
	packet[9] = 6
	copy(packet[12:16], net.ParseIP(host).To4())
	copy(packet[16:20], net.ParseIP(peer).To4())
	binary.BigEndian.PutUint16(packet[20:], 50000)
	binary.BigEndian.PutUint16(packet[22:], 443)
	packet[32] = 0x50
	record := make([]byte, 16)
	binary.LittleEndian.PutUint32(record, uint32(at.Unix()))
	binary.LittleEndian.PutUint32(record[8:], uint32(len(packet)))
	binary.LittleEndian.PutUint32(record[12:], uint32(len(packet)))
	return append(record, packet...)
}
