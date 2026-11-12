package learning_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"project-sentinel/internal/alert"
	"project-sentinel/internal/collect"
	"project-sentinel/internal/core"
	"project-sentinel/internal/detect"
	"project-sentinel/internal/learning"
	"project-sentinel/internal/report"
	"project-sentinel/internal/store"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// This accelerated-clock integration uses actual PCAP decoding and SQLite stores,
// not the presentation seeder. It does not claim physical adapter coverage.
func TestLiveWorkflowPCAPLearningDriftReviewExport(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "workflow.db")
	obs, err := store.OpenSQLiteObservationStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer obs.Close()
	bs, err := store.OpenSQLiteBaselineStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer bs.Close()
	cs, err := store.OpenSQLiteChangeStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	learner, err := learning.New(ctx, path, obs, bs)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { learner.Close() }()
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	host := "192.168.15.2"
	ingest := func(times []time.Time, peer string, payload int) {
		t.Helper()
		data := workflowPCAP(times, host, peer, payload)
		c, err := collect.NewStreamingPacketCollector(collect.WithStreamingReader(bytes.NewReader(data)), collect.WithStreamingTail(false), collect.WithStreamingFlush(obs.SaveObservations))
		if err != nil {
			t.Fatal(err)
		}
		c.EnableLiveMetadata(nil)
		if err = c.Start(ctx); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(3 * time.Second)
		for c.CollectionDiagnostics().Running && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		if c.CollectionDiagnostics().Running {
			t.Fatal("stream did not finish")
		}
		if err = c.Close(); err != nil {
			t.Fatal(err)
		}

	}
	heartbeat := func(a, b time.Time) {
		t.Helper()
		for at := a; !at.After(b); at = at.Add(5 * time.Second) {
			if err := learner.Heartbeat(ctx, "controlled-capture", at); err != nil {
				t.Fatal(err)
			}
		}
	}
	heartbeat(start, start)
	if err = learner.Start(ctx, "standard", start); err != nil {
		t.Fatal(err)
	}
	times := []time.Time{}
	for i := 0; i < 31; i++ {
		times = append(times, start.Add(time.Duration(i)*time.Minute+time.Second))
	}
	ingest(times, "203.0.113.10", 0)
	approvedAt := start.Add(31*time.Minute + 10*time.Second)
	heartbeat(start.Add(5*time.Second), approvedAt)
	if err = learner.Review(ctx, approvedAt); err != nil {
		t.Fatal(err)
	}
	if err = learner.Approve(ctx, host, approvedAt); err != nil {
		t.Fatal(err)
	}
	old, err := bs.GetCurrent(ctx, host)
	if err != nil || old.NormalVolume.Max != 40 {
		t.Fatalf("learned profile %+v %v", old, err)
	}
	times = nil
	for i := 0; i < 180; i++ {
		times = append(times, start.Add(time.Hour+time.Duration(i)*time.Minute+time.Second))
	}
	ingest(times, "203.0.113.20", 160)
	driftAt := start.Add(4*time.Hour + 20*time.Second)
	heartbeat(approvedAt.Add(5*time.Second), driftAt)
	detector, _ := detect.New(bs, detect.DefaultConfig())
	window := start.Add(time.Hour)
	observations, err := obs.ListObservations(ctx, host, window, window.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	found, err := detector.Detect(ctx, observations, window, window.Add(time.Minute), driftAt)
	if err != nil || len(found) != 2 {
		t.Fatalf("expected destination + volume deviations, got %+v %v", found, err)
	}
	for _, f := range found {
		if err = cs.Save(ctx, f); err != nil {
			t.Fatal(err)
		}
	}
	var received atomic.Int32
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { received.Add(1); w.WriteHeader(204) }))
	defer receiver.Close()
	dispatch := alert.NewDispatcher(alert.WithStore(cs), alert.WithSink(alert.NewWebhookSink(receiver.URL)), alert.WithMinRisk(core.RiskMedium))
	if _, err = dispatch.Dispatch(ctx, found); err != nil {
		t.Fatal(err)
	}
	if received.Load() != 1 {
		t.Fatalf("expected one eligible medium alert, got %d", received.Load())
	}
	notes := "Reviewed controlled traffic"
	status := core.StatusExplained
	if _, err = cs.UpdateReview(ctx, found[0].ID, core.ReviewUpdate{Notes: &notes, Status: &status}, driftAt); err != nil {
		t.Fatal(err)
	}
	if err = learner.AnalyzeDrift(ctx, driftAt); err != nil {
		t.Fatal(err)
	}
	state, err := learner.Status(ctx, driftAt)
	if err != nil || len(state.Drift) != 1 {
		t.Fatalf("missing measured drift proposal %+v %v", state.Drift, err)
	}
	if err = learner.ResolveDrift(ctx, state.Drift[0].ID, true, driftAt); err != nil {
		t.Fatal(err)
	}
	current, err := bs.GetCurrent(ctx, host)
	if err != nil || current.Version == old.Version || current.NormalVolume.Max != 200 {
		t.Fatalf("drift approval %+v %v", current, err)
	}
	post := start.Add(4*time.Hour + time.Minute)
	ingest([]time.Time{post.Add(time.Second)}, "203.0.113.20", 160)
	later, _ := obs.ListObservations(ctx, host, post, post.Add(time.Minute))
	future, err := detector.Detect(ctx, later, post, post.Add(time.Minute), post.Add(time.Minute))
	if err != nil || len(future) != 0 {
		t.Fatalf("approved profile did not govern future detection: %+v %v", future, err)
	}
	learner.Close()
	learner, err = learning.New(ctx, path, obs, bs)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := cs.Get(ctx, found[0].ID)
	if err != nil || saved.DetectedBaseline.Version != old.Version || saved.Notes != notes || saved.RiskAssessment == nil {
		t.Fatalf("historical finding changed %+v %v", saved, err)
	}
	audit, err := report.GenerateWithScope(ctx, obs, bs, cs, learner, start, post.Add(time.Minute), post.Add(time.Minute), true)
	if err != nil || audit.Consistency != "sqlite_snapshot" || len(audit.Findings) != 2 {
		t.Fatalf("audit %+v %v", audit, err)
	}
	var html bytes.Buffer
	if err = audit.HTML(&html); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{notes, old.Version, current.Version, "behavioral-risk-v1", "excluded_policy", "delivered"} {
		if !strings.Contains(html.String(), text) {
			t.Fatalf("audit omitted %s", text)
		}
	}
}
func workflowPCAP(times []time.Time, host, peer string, payload int) []byte {
	var b bytes.Buffer
	header := make([]byte, 24)
	binary.LittleEndian.PutUint32(header, 0xa1b2c3d4)
	binary.LittleEndian.PutUint16(header[4:], 2)
	binary.LittleEndian.PutUint16(header[6:], 4)
	binary.LittleEndian.PutUint32(header[16:], 65535)
	binary.LittleEndian.PutUint32(header[20:], 12)
	b.Write(header)
	for _, at := range times {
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
		b.Write(record)
		b.Write(packet)
	}
	return b.Bytes()
}
