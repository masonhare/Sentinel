package app_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"project-sentinel/internal/app"
	"project-sentinel/internal/collect"
	"project-sentinel/internal/config"
	"project-sentinel/internal/core"
	"project-sentinel/internal/health"
	"project-sentinel/internal/store"
)

func testConfig() config.Config {
	return config.Config{
		ServiceName: "sentinel-test",
		Environment: "test",
		Port:        8080,
		Timeout:     time.Second,
	}
}

func newTestApp(t *testing.T, cfg config.Config, opts ...app.Option) *app.App {
	t.Helper()
	a, err := app.New(cfg, opts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	})
	return a
}

type countingObservationStore struct {
	core.ObservationStore
	mu         sync.Mutex
	saves      int
	savedTwice chan struct{}
	once       sync.Once
}

func (s *countingObservationStore) SaveObservations(ctx context.Context, observations []core.Observation) error {
	if err := s.ObservationStore.SaveObservations(ctx, observations); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saves++
	if s.saves >= 2 {
		s.once.Do(func() { close(s.savedTwice) })
	}
	return nil
}

func TestApp_ReadyOutputWithoutCollector(t *testing.T) {
	cfg := testConfig()
	application := newTestApp(t, cfg)

	var buf bytes.Buffer
	if err := application.Run(context.Background(), &buf); err != nil {
		t.Fatalf("unexpected Run error: %v", err)
	}

	expected := "sentinel-test core ready in test mode\n"
	if buf.String() != expected {
		t.Errorf("got %q, want %q", buf.String(), expected)
	}
}

func TestApp_HealthCheckFailure(t *testing.T) {
	cfg := testConfig()
	unhealthyChecker := health.NewChecker(config.Config{
		ServiceName: "", // blank service name triggers health failure
		Environment: "test",
	})
	application := newTestApp(t, cfg, app.WithHealthChecker(unhealthyChecker))

	var buf bytes.Buffer
	err := application.Run(context.Background(), &buf)
	if err == nil {
		t.Fatal("expected health check error, got nil")
	}
	if !strings.Contains(err.Error(), "health check failed") {
		t.Errorf("expected health check failure message, got: %v", err)
	}
}

func TestApp_IngestionUpdatesStorage_InMemory(t *testing.T) {
	ctx := context.Background()
	cfg := testConfig()

	normal := collect.NormalEvaluationScenario()
	collector := collect.NewFixtureCollector(normal.Observations)
	obsStore := store.NewObservationMemoryStore()

	application := newTestApp(t, cfg,
		app.WithCollector(collector),
		app.WithObservationStore(obsStore),
	)

	stored, err := application.Ingest(ctx)
	if err != nil {
		t.Fatalf("unexpected Ingest error: %v", err)
	}
	if len(stored) != len(normal.Observations) {
		t.Fatalf("ingested %d observations, want %d", len(stored), len(normal.Observations))
	}

	// Verify storage was updated
	start := normal.Observations[0].ObservedAt.Truncate(time.Hour)
	end := start.Add(time.Hour)
	queried, err := obsStore.ListObservations(ctx, "laptop-a", start, end)
	if err != nil {
		t.Fatalf("unexpected query error: %v", err)
	}
	if len(queried) != 2 {
		t.Errorf("expected 2 stored observations for laptop-a, got %d", len(queried))
	}
}

func TestApp_IngestionUpdatesStorage_SQLite(t *testing.T) {
	ctx := context.Background()
	cfg := testConfig()
	dbDir := t.TempDir()
	dbPath := filepath.Join(dbDir, "test-sentinel.db")

	sObs, err := store.OpenSQLiteObservationStore(ctx, dbPath)
	if err != nil {
		t.Fatalf("failed to open sqlite observation store: %v", err)
	}
	defer sObs.Close()

	sBase, err := store.OpenSQLiteBaselineStore(ctx, dbPath)
	if err != nil {
		t.Fatalf("failed to open sqlite baseline store: %v", err)
	}
	defer sBase.Close()

	normal := collect.NormalEvaluationScenario()
	collector := collect.NewFixtureCollector(normal.Observations)

	application := newTestApp(t, cfg,
		app.WithCollector(collector),
		app.WithObservationStore(sObs),
		app.WithBaselineStore(sBase),
	)

	stored, err := application.Ingest(ctx)
	if err != nil {
		t.Fatalf("unexpected Ingest error: %v", err)
	}
	if len(stored) != len(normal.Observations) {
		t.Fatalf("ingested %d observations, want %d", len(stored), len(normal.Observations))
	}

	// Verify SQLite store was updated
	start := normal.Observations[0].ObservedAt.Truncate(time.Hour)
	end := start.Add(time.Hour)
	queried, err := sObs.ListObservations(ctx, "laptop-a", start, end)
	if err != nil {
		t.Fatalf("unexpected query error: %v", err)
	}
	if len(queried) != 2 {
		t.Errorf("expected 2 stored observations in SQLite for laptop-a, got %d", len(queried))
	}
}

func TestApp_RunCycle_NormalFixtureProducesNoChanges(t *testing.T) {
	ctx := context.Background()
	cfg := testConfig()

	normal := collect.NormalEvaluationScenario()
	collector := collect.NewFixtureCollector(normal.Observations)

	application := newTestApp(t, cfg, app.WithCollector(collector))

	// Seed normal baseline
	if _, err := application.SeedNormalBaselines(ctx); err != nil {
		t.Fatalf("failed to seed normal baselines: %v", err)
	}

	changes, err := application.RunCycle(ctx, time.Time{}, time.Time{}, time.Time{})
	if err != nil {
		t.Fatalf("unexpected RunCycle error: %v", err)
	}
	if len(changes) != 0 {
		t.Fatalf("expected 0 changes for normal scenario, got %d: %+v", len(changes), changes)
	}

	if len(application.Changes()) != 0 {
		t.Fatalf("expected 0 stored changes, got %d", len(application.Changes()))
	}
}

func TestApp_RunCycle_ChangedScenarios(t *testing.T) {
	ctx := context.Background()
	expectedDeviations := map[string]string{
		"new-device":      "unknown-phone",
		"volume-spike":    "laptop-a",
		"new-destination": "camera-front",
		"unusual-timing":  "printer-office",
	}

	for _, scenario := range collect.ChangedEvaluationScenarios() {
		t.Run(scenario.Name, func(t *testing.T) {
			cfg := testConfig()

			// Timestamp shift +24h to simulate next-day detection
			shiftedObs := append([]core.Observation(nil), scenario.Observations...)
			for i := range shiftedObs {
				shiftedObs[i].ObservedAt = shiftedObs[i].ObservedAt.Add(24 * time.Hour)
			}
			collector := collect.NewFixtureCollector(shiftedObs)

			application := newTestApp(t, cfg, app.WithCollector(collector))

			// Seed normal baselines
			if _, err := application.SeedNormalBaselines(ctx); err != nil {
				t.Fatalf("failed to seed normal baselines: %v", err)
			}

			start := shiftedObs[0].ObservedAt.Truncate(time.Hour)
			end := start.Add(time.Hour)
			changes, err := application.RunCycle(ctx, start, end, end)
			if err != nil {
				t.Fatalf("unexpected RunCycle error: %v", err)
			}

			if len(changes) != 1 {
				t.Fatalf("expected 1 change for %s, got %d", scenario.Name, len(changes))
			}

			change := changes[0]
			expectedDevice := expectedDeviations[scenario.Name]
			if change.DeviceID != expectedDevice {
				t.Errorf("got device %q, want %q", change.DeviceID, expectedDevice)
			}
			if !strings.HasPrefix(change.ID, scenario.Name+"-") {
				t.Errorf("expected ID prefix %q, got %q", scenario.Name, change.ID)
			}
			if !change.Risk.Valid() || change.RiskAssessment == nil {
				t.Errorf("got risk %q, want medium", change.Risk)
			}
			if change.Status != core.StatusDetected {
				t.Errorf("got status %q, want detected", change.Status)
			}

			// Verify change was persisted in changeStore
			storedChanges := application.Changes()
			if len(storedChanges) != 1 {
				t.Fatalf("expected 1 stored change, got %d", len(storedChanges))
			}
			if storedChanges[0].ID != change.ID {
				t.Errorf("stored change ID %q does not match %q", storedChanges[0].ID, change.ID)
			}
		})
	}
}

func TestApp_ScheduledAnalysisRunsRepeatedCycles(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cfg := testConfig()
	normal := collect.NormalEvaluationScenario()
	obsStore := &countingObservationStore{
		ObservationStore: store.NewObservationMemoryStore(),
		savedTwice:       make(chan struct{}),
	}
	application := newTestApp(t, cfg,
		app.WithCollector(collect.NewFixtureCollector(normal.Observations)),
		app.WithObservationStore(obsStore),
	)
	if _, err := application.SeedNormalBaselines(ctx); err != nil {
		t.Fatalf("failed to seed normal baselines: %v", err)
	}

	var buf bytes.Buffer
	done, err := application.StartScheduledAnalysis(ctx, 5*time.Millisecond, &buf)
	if err != nil {
		t.Fatalf("StartScheduledAnalysis returned error: %v", err)
	}
	select {
	case <-obsStore.savedTwice:
	case <-time.After(time.Second):
		t.Fatal("scheduler did not run two analysis cycles")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("scheduled analysis returned error: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("scheduler did not stop after cancellation")
	}

	start := normal.Observations[0].ObservedAt.Truncate(time.Hour)
	stored, err := obsStore.ListObservations(context.Background(), "laptop-a", start, start.Add(time.Hour))
	if err != nil {
		t.Fatalf("unexpected observation query error: %v", err)
	}
	if len(stored) < 4 {
		t.Fatalf("expected at least two saved cycles for laptop-a, got %d observations", len(stored))
	}
	output := buf.String()
	if !strings.Contains(output, "scheduled analysis enabled every 5ms") {
		t.Fatalf("missing scheduler start output: %s", output)
	}
	if !strings.Contains(output, "scheduled analysis detected 0 behavioral change(s)") {
		t.Fatalf("missing scheduler cycle output: %s", output)
	}
}

func TestApp_ScheduledAnalysisValidation(t *testing.T) {
	cfg := testConfig()
	application := newTestApp(t, cfg, app.WithCollector(collect.NewFixtureCollector(collect.NormalEvaluationScenario().Observations)))
	if _, err := application.StartScheduledAnalysis(context.Background(), 0, io.Discard); err == nil {
		t.Fatal("accepted non-positive analysis interval")
	}

	withoutCollector := newTestApp(t, cfg)
	if _, err := withoutCollector.StartScheduledAnalysis(context.Background(), time.Second, io.Discard); !errors.Is(err, app.ErrNoCollector) {
		t.Fatalf("got %v, want ErrNoCollector", err)
	}
}

func TestApp_Run_ReportsDetectedChanges(t *testing.T) {
	ctx := context.Background()
	cfg := testConfig()

	// Use changed scenario: new-device
	scenario := collect.ChangedEvaluationScenarios()[0] // new-device
	shiftedObs := append([]core.Observation(nil), scenario.Observations...)
	for i := range shiftedObs {
		shiftedObs[i].ObservedAt = shiftedObs[i].ObservedAt.Add(24 * time.Hour)
	}

	collector := collect.NewFixtureCollector(shiftedObs)
	application := newTestApp(t, cfg, app.WithCollector(collector))

	// Seed normal baselines
	if _, err := application.SeedNormalBaselines(ctx); err != nil {
		t.Fatalf("failed to seed normal baselines: %v", err)
	}

	var buf bytes.Buffer
	if err := application.Run(ctx, &buf); err != nil {
		t.Fatalf("unexpected Run error: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "sentinel-test core ready in test mode") {
		t.Errorf("missing ready line in output: %s", output)
	}
	if !strings.Contains(output, "ingested 1 observation(s)") {
		t.Errorf("missing ingestion count in output: %s", output)
	}
	if !strings.Contains(output, "detected 1 behavioral change(s):") {
		t.Errorf("missing detection header in output: %s", output)
	}
	if !strings.Contains(output, "unknown-phone") {
		t.Errorf("missing device ID in output: %s", output)
	}
}

func TestApp_ConfigurationFixtureScenario(t *testing.T) {
	cfg := config.Config{
		ServiceName:     "sentinel-auto",
		Environment:     "test",
		FixtureScenario: "volume-spike",
	}

	application := newTestApp(t, cfg)

	var buf bytes.Buffer
	if err := application.Run(context.Background(), &buf); err != nil {
		t.Fatalf("unexpected Run error: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "detected 1 behavioral change(s):") {
		t.Errorf("expected detection in output: %s", output)
	}
	if !strings.Contains(output, "laptop-a") {
		t.Errorf("expected laptop-a in output: %s", output)
	}
}

func TestApp_Cancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	cfg := testConfig()
	normal := collect.NormalEvaluationScenario()
	collector := collect.NewFixtureCollector(normal.Observations)
	application := newTestApp(t, cfg, app.WithCollector(collector))

	if _, err := application.Ingest(ctx); err == nil {
		t.Error("expected context canceled error from Ingest")
	}

	if _, err := application.DetectChanges(ctx, normal.Observations, time.Now(), time.Now().Add(time.Hour), time.Now()); err == nil {
		t.Error("expected context canceled error from DetectChanges")
	}

	if _, err := application.RunCycle(ctx, time.Time{}, time.Time{}, time.Time{}); err == nil {
		t.Error("expected context canceled error from RunCycle")
	}
}

// Helpers for PCAP test generation
func makeTestTCPPacket(srcIP, dstIP net.IP, srcPort, dstPort uint16, payloadLen int) []byte {
	eth := make([]byte, 14)
	copy(eth[0:6], []byte{0x00, 0x11, 0x22, 0x33, 0x44, 0x55})
	copy(eth[6:12], []byte{0x66, 0x77, 0x88, 0x99, 0xaa, 0xbb})
	binary.BigEndian.PutUint16(eth[12:14], 0x0800) // IPv4

	ipLen := 20 + 20 + payloadLen
	ip := make([]byte, 20)
	ip[0] = 0x45
	binary.BigEndian.PutUint16(ip[2:4], uint16(ipLen))
	ip[9] = 6 // TCP
	copy(ip[12:16], srcIP.To4())
	copy(ip[16:20], dstIP.To4())

	tcp := make([]byte, 20)
	binary.BigEndian.PutUint16(tcp[0:2], srcPort)
	binary.BigEndian.PutUint16(tcp[2:4], dstPort)
	tcp[12] = 0x50

	payload := make([]byte, payloadLen)
	var full []byte
	full = append(full, eth...)
	full = append(full, ip...)
	full = append(full, tcp...)
	full = append(full, payload...)
	return full
}

func writeTestPCAPFile(t *testing.T, packets [][]byte, packetTimes []time.Time) string {
	t.Helper()
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0xa1b2c3d4))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(2))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(4))
	_ = binary.Write(&buf, binary.LittleEndian, int32(0))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(65535))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(1)) // LinkType Ethernet

	for i, pkt := range packets {
		pktTime := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)
		if i < len(packetTimes) {
			pktTime = packetTimes[i]
		}
		sec := uint32(pktTime.Unix())
		usec := uint32(pktTime.Nanosecond() / 1000)
		_ = binary.Write(&buf, binary.LittleEndian, sec)
		_ = binary.Write(&buf, binary.LittleEndian, usec)
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(pkt)))
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(pkt)))
		buf.Write(pkt)
	}

	pcapPath := filepath.Join(t.TempDir(), "test.pcap")
	if err := os.WriteFile(pcapPath, buf.Bytes(), 0600); err != nil {
		t.Fatalf("write pcap file: %v", err)
	}
	return pcapPath
}

func TestApp_Configuration_PCAPSource(t *testing.T) {
	pkt := makeTestTCPPacket(net.ParseIP("192.168.1.50"), net.ParseIP("93.184.216.34"), 54321, 443, 200)
	pcapPath := writeTestPCAPFile(t, [][]byte{pkt}, nil)

	cfg := config.Config{
		ServiceName:     "sentinel-pcap-test",
		Environment:     "test",
		CollectorSource: "pcap",
		PCAPPath:        pcapPath,
	}

	application := newTestApp(t, cfg)
	var buf bytes.Buffer
	if err := application.Run(context.Background(), &buf); err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, "ingested 1 observation(s)") {
		t.Errorf("expected 1 observation ingested, got: %s", out)
	}

	// Verify observations in store
	start := time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC)
	obs, err := application.ObservationStore().ListObservations(context.Background(), "192.168.1.50", start, end)
	if err != nil {
		t.Fatalf("ListObservations failed: %v", err)
	}
	if len(obs) != 1 {
		t.Fatalf("expected 1 stored observation, got %d", len(obs))
	}
	if obs[0].Destination != "93.184.216.34" || obs[0].Protocol != "https" {
		t.Errorf("unexpected observation details: %+v", obs[0])
	}
}

func TestApp_Configuration_FlowSource_Formats(t *testing.T) {
	tests := []struct {
		name       string
		format     string
		createFile func(t *testing.T) string
		wantDev    string
		wantDst    string
		wantProto  string
	}{
		{
			name:   "JSON format auto",
			format: "auto",
			createFile: func(t *testing.T) string {
				content := "{\"deviceId\":\"laptop-a\",\"destination\":\"93.184.216.34\",\"protocol\":\"https\",\"bytes\":1500,\"connections\":3,\"observedAt\":\"2026-09-21T09:15:00Z\"}\n"
				path := filepath.Join(t.TempDir(), "flow.json")
				if err := os.WriteFile(path, []byte(content), 0600); err != nil {
					t.Fatalf("write json flow: %v", err)
				}
				return path
			},
			wantDev:   "laptop-a",
			wantDst:   "93.184.216.34",
			wantProto: "https",
		},
		{
			name:   "CSV explicit format",
			format: "csv",
			createFile: func(t *testing.T) string {
				content := "deviceId,destination,protocol,bytes,connections,observedAt\nlaptop-b,1.1.1.1,dns,256,2,2026-09-21T09:30:00Z\n"
				path := filepath.Join(t.TempDir(), "flow.csv")
				if err := os.WriteFile(path, []byte(content), 0600); err != nil {
					t.Fatalf("write csv flow: %v", err)
				}
				return path
			},
			wantDev:   "laptop-b",
			wantDst:   "1.1.1.1",
			wantProto: "dns",
		},
		{
			name:   "NetFlow v5 format",
			format: "netflow5",
			createFile: func(t *testing.T) string {
				var buf bytes.Buffer
				// NetFlow v5 Header (24 bytes): version 5, count 1
				_ = binary.Write(&buf, binary.BigEndian, uint16(5))
				_ = binary.Write(&buf, binary.BigEndian, uint16(1))
				_ = binary.Write(&buf, binary.BigEndian, uint32(1000))
				_ = binary.Write(&buf, binary.BigEndian, uint32(1790000000)) // unix secs
				_ = binary.Write(&buf, binary.BigEndian, uint32(0))          // unix nsecs
				_ = binary.Write(&buf, binary.BigEndian, uint32(1))
				_ = binary.Write(&buf, binary.BigEndian, byte(0))
				_ = binary.Write(&buf, binary.BigEndian, byte(0))
				_ = binary.Write(&buf, binary.BigEndian, uint16(0))

				// NetFlow v5 Record (48 bytes)
				rec := make([]byte, 48)
				copy(rec[0:4], net.ParseIP("192.168.1.100").To4())
				copy(rec[4:8], net.ParseIP("8.8.8.8").To4())
				binary.BigEndian.PutUint32(rec[16:20], 5)   // pkts
				binary.BigEndian.PutUint32(rec[20:24], 500) // octets
				binary.BigEndian.PutUint16(rec[32:34], 12345)
				binary.BigEndian.PutUint16(rec[34:36], 53) // dst port = dns
				rec[38] = 17                               // proto UDP
				buf.Write(rec)

				path := filepath.Join(t.TempDir(), "flow.bin")
				if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
					t.Fatalf("write netflow file: %v", err)
				}
				return path
			},
			wantDev:   "192.168.1.100",
			wantDst:   "8.8.8.8",
			wantProto: "dns",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			filePath := tc.createFile(t)
			cfg := config.Config{
				ServiceName:     "sentinel-flow-test",
				Environment:     "test",
				CollectorSource: "flow",
				FlowPath:        filePath,
				FlowFormat:      tc.format,
			}

			application := newTestApp(t, cfg)
			var buf bytes.Buffer
			if err := application.Run(context.Background(), &buf); err != nil {
				t.Fatalf("Run failed: %v", err)
			}

			start := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
			end := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
			obs, err := application.ObservationStore().ListObservations(context.Background(), tc.wantDev, start, end)
			if err != nil {
				t.Fatalf("ListObservations failed: %v", err)
			}
			if len(obs) != 1 {
				t.Fatalf("expected 1 observation, got %d", len(obs))
			}
			if obs[0].Destination != tc.wantDst || obs[0].Protocol != tc.wantProto {
				t.Errorf("expected dst=%s proto=%s, got dst=%s proto=%s",
					tc.wantDst, tc.wantProto, obs[0].Destination, obs[0].Protocol)
			}
		})
	}
}

func TestApp_ScheduledAnalysis_WithPCAPRepeated(t *testing.T) {
	pkt := makeTestTCPPacket(net.ParseIP("192.168.1.50"), net.ParseIP("93.184.216.34"), 54321, 443, 200)
	pcapPath := writeTestPCAPFile(t, [][]byte{pkt}, nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	obsStore := &countingObservationStore{
		ObservationStore: store.NewObservationMemoryStore(),
		savedTwice:       make(chan struct{}),
	}

	cfg := config.Config{
		ServiceName:     "sentinel-pcap-sched",
		Environment:     "test",
		CollectorSource: "pcap",
		PCAPPath:        pcapPath,
	}

	application := newTestApp(t, cfg, app.WithObservationStore(obsStore))

	var buf bytes.Buffer
	done, err := application.StartScheduledAnalysis(ctx, 10*time.Millisecond, &buf)
	if err != nil {
		t.Fatalf("StartScheduledAnalysis failed: %v", err)
	}

	select {
	case <-obsStore.savedTwice:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduled pcap analysis did not run twice")
	}
	cancel()
	_ = <-done

	out := buf.String()
	if !strings.Contains(out, "scheduled analysis enabled every 10ms") {
		t.Errorf("missing scheduler enable message: %s", out)
	}
}

func TestApp_ScheduledAnalysis_EmptySkipped(t *testing.T) {
	// Empty PCAP file (zero bytes)
	emptyPCAP := filepath.Join(t.TempDir(), "empty.pcap")
	if err := os.WriteFile(emptyPCAP, []byte{}, 0600); err != nil {
		t.Fatalf("write empty file: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := config.Config{
		ServiceName:     "sentinel-empty-test",
		Environment:     "test",
		CollectorSource: "pcap",
		PCAPPath:        emptyPCAP,
	}

	application := newTestApp(t, cfg)
	var buf bytes.Buffer
	done, err := application.StartScheduledAnalysis(ctx, 10*time.Millisecond, &buf)
	if err != nil {
		t.Fatalf("StartScheduledAnalysis failed: %v", err)
	}

	// Give it enough time to run a cycle and skip
	time.Sleep(35 * time.Millisecond)
	cancel()
	_ = <-done

	out := buf.String()
	if !strings.Contains(out, "scheduled analysis skipped: no observations collected") {
		t.Errorf("expected skip message in output, got: %s", out)
	}
}

func TestApp_Configuration_StartupErrors(t *testing.T) {
	tempDir := t.TempDir()

	tests := []struct {
		name        string
		cfg         config.Config
		errContains string
	}{
		{
			name: "nonexistent pcap file",
			cfg: config.Config{
				CollectorSource: "pcap",
				PCAPPath:        filepath.Join(tempDir, "missing.pcap"),
			},
			errContains: "open pcap file",
		},
		{
			name: "directory specified for pcap path",
			cfg: config.Config{
				CollectorSource: "pcap",
				PCAPPath:        tempDir,
			},
			errContains: "is a directory",
		},
		{
			name: "nonexistent flow file",
			cfg: config.Config{
				CollectorSource: "flow",
				FlowPath:        filepath.Join(tempDir, "missing.json"),
			},
			errContains: "open flow log file",
		},
		{
			name: "directory specified for flow path",
			cfg: config.Config{
				CollectorSource: "flow",
				FlowPath:        tempDir,
			},
			errContains: "is a directory",
		},
		{
			name: "unknown fixture scenario",
			cfg: config.Config{
				CollectorSource: "fixture",
				FixtureScenario: "nonexistent-scenario",
			},
			errContains: "unknown fixture scenario",
		},
		{
			name: "unsupported flow format",
			cfg: config.Config{
				CollectorSource: "flow",
				FlowPath:        filepath.Join(tempDir, "dummy.txt"),
				FlowFormat:      "xml",
			},
			errContains: "unsupported flow format",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := app.New(tc.cfg)
			if err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
			if !strings.Contains(err.Error(), tc.errContains) {
				t.Errorf("expected error containing %q, got: %v", tc.errContains, err)
			}
		})
	}
}

func TestApp_SQLiteClosedWhenCollectorWiringFails(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "cleanup-test.db")
	cfg := config.Config{
		DatabasePath:    dbPath,
		CollectorSource: "pcap",
		PCAPPath:        filepath.Join(t.TempDir(), "nonexistent.pcap"),
	}

	_, err := app.New(cfg)
	if err == nil {
		t.Fatal("expected startup error, got nil")
	}

	// Verify database file is not locked and can be opened cleanly
	store, openErr := store.OpenSQLiteObservationStore(context.Background(), dbPath)
	if openErr != nil {
		t.Fatalf("expected database to be unlocked after failed app.New, got: %v", openErr)
	}
	_ = store.Close()
}

func TestApp_StreamingPCAPWiring(t *testing.T) {
	pkt := makeTestTCPPacket(net.ParseIP("192.168.1.50"), net.ParseIP("93.184.216.34"), 54321, 443, 200)
	pcapPath := writeTestPCAPFile(t, [][]byte{pkt}, nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := config.Config{
		ServiceName:         "sentinel-stream-pcap",
		Environment:         "test",
		CollectorSource:     "pcap",
		PCAPPath:            pcapPath,
		PCAPStream:          true,
		StreamFlushInterval: 50 * time.Millisecond,
	}

	application := newTestApp(t, cfg)
	var buf bytes.Buffer
	if err := application.Run(ctx, &buf); err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	if !strings.Contains(buf.String(), "streaming collector active") {
		t.Errorf("expected streaming collector active message, got: %s", buf.String())
	}

	// Wait for streaming collector to process file and flush
	time.Sleep(120 * time.Millisecond)

	start := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	obs, err := application.ObservationStore().ListObservations(context.Background(), "192.168.1.50", start, end)
	if err != nil {
		t.Fatalf("ListObservations failed: %v", err)
	}
	if len(obs) != 1 {
		t.Fatalf("expected 1 observation ingested via streaming, got %d", len(obs))
	}
}

func TestApp_NetFlowListenerWiring(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := config.Config{
		ServiceName:         "sentinel-netflow-test",
		Environment:         "test",
		CollectorSource:     "netflow",
		NetFlowListenAddr:   "127.0.0.1:0",
		StreamFlushInterval: 50 * time.Millisecond,
	}

	application := newTestApp(t, cfg)
	var buf bytes.Buffer
	if err := application.Run(ctx, &buf); err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	if !strings.Contains(buf.String(), "streaming collector active") {
		t.Errorf("expected streaming collector active message, got: %s", buf.String())
	}

	listener, ok := application.Collector().(*collect.NetFlowListener)
	if !ok {
		t.Fatalf("expected collector to be *collect.NetFlowListener, got %T", application.Collector())
	}
	addr := listener.Addr()
	if addr == nil {
		t.Fatal("expected listener to be bound with valid address")
	}

	// Send a NetFlow v5 packet to the listener
	var packetBuf bytes.Buffer
	_ = binary.Write(&packetBuf, binary.BigEndian, uint16(5))
	_ = binary.Write(&packetBuf, binary.BigEndian, uint16(1))
	_ = binary.Write(&packetBuf, binary.BigEndian, uint32(1000))
	_ = binary.Write(&packetBuf, binary.BigEndian, uint32(1790000000))
	_ = binary.Write(&packetBuf, binary.BigEndian, uint32(0))
	_ = binary.Write(&packetBuf, binary.BigEndian, uint32(1))
	_ = binary.Write(&packetBuf, binary.BigEndian, byte(0))
	_ = binary.Write(&packetBuf, binary.BigEndian, byte(0))
	_ = binary.Write(&packetBuf, binary.BigEndian, uint16(0))

	rec := make([]byte, 48)
	copy(rec[0:4], net.ParseIP("192.168.1.120").To4())
	copy(rec[4:8], net.ParseIP("8.8.8.8").To4())
	binary.BigEndian.PutUint32(rec[16:20], 3)
	binary.BigEndian.PutUint32(rec[20:24], 300)
	binary.BigEndian.PutUint16(rec[32:34], 12345)
	binary.BigEndian.PutUint16(rec[34:36], 53)
	rec[38] = 17
	packetBuf.Write(rec)

	conn, err := net.Dial("udp", addr.String())
	if err != nil {
		t.Fatalf("dial netflow listener: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Write(packetBuf.Bytes()); err != nil {
		t.Fatalf("send netflow datagram: %v", err)
	}

	// Wait for ticker flush
	time.Sleep(120 * time.Millisecond)

	start := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	obs, err := application.ObservationStore().ListObservations(context.Background(), "192.168.1.120", start, end)
	if err != nil {
		t.Fatalf("ListObservations failed: %v", err)
	}
	if len(obs) != 1 {
		t.Fatalf("expected 1 observation ingested via netflow listener, got %d", len(obs))
	}
	if obs[0].Destination != "8.8.8.8" || obs[0].Protocol != "dns" {
		t.Errorf("expected dst=8.8.8.8 proto=dns, got dst=%s proto=%s", obs[0].Destination, obs[0].Protocol)
	}
}
