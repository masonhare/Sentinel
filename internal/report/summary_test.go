package report

import (
	"bytes"
	"context"
	"errors"
	"project-sentinel/internal/core"
	"project-sentinel/internal/store"
	"strings"
	"testing"
	"time"
)

type brokenReader struct{ ObservationReader }

func (brokenReader) ListDevices(context.Context) ([]core.DeviceTraffic, error) {
	return nil, errors.New("store unavailable")
}
func TestSummaryDoesNotReturnSuccessOnStoreFailure(t *testing.T) {
	_, err := Generate(context.Background(), brokenReader{}, store.NewBaselineMemoryStore(), store.NewChangeMemoryStore(), nil, time.Now().Add(-time.Hour), time.Now(), time.Now())
	if err == nil {
		t.Fatal("silently returned incomplete report")
	}
}
func TestDriftUsesOnlyFullAlignedBuckets(t *testing.T) {
	ctx := context.Background()
	o := store.NewObservationMemoryStore()
	b := store.NewBaselineMemoryStore()
	start := time.Date(2026, 10, 1, 12, 30, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	_ = o.SaveObservations(ctx, []core.Observation{{DeviceID: "a", Destination: "x", Protocol: "tcp", Bytes: 100, Connections: 1, ObservedAt: start}, {DeviceID: "a", Destination: "x", Protocol: "tcp", Bytes: 100, Connections: 1, ObservedAt: start.Add(40 * time.Minute)}})
	_ = b.Save(ctx, core.BaselineSnapshot{DeviceID: "a", LearnedFrom: start.Add(-time.Hour), LearnedUntil: start, BuiltAt: start, MeasurementWindow: time.Hour, NormalVolume: core.ByteRange{Max: 10}})
	r, err := Generate(ctx, o, b, store.NewChangeMemoryStore(), nil, start, end, end)
	if err != nil {
		t.Fatal(err)
	}
	d := r.Inventory[0].Drift
	if d.FullAlignedBucketsWithObservations != 0 || d.PeakToNormalMaxRatio != nil || d.ProtocolComparisonAvailable {
		t.Fatal("partial edge buckets or unrecorded protocols treated as complete", d)
	}
}
func TestMarkdownEscapesDeviceAndReviewText(t *testing.T) {
	var out bytes.Buffer
	r := Summary{Inventory: []Device{{DeviceID: "a", Name: "[click](javascript:alert(1))|<script>\n# heading"}}, Findings: []Finding{{Notes: "<img src=x>|\n# malicious"}}}
	if err := r.Markdown(&out); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	if strings.Contains(s, "<script>") || strings.Contains(s, "<img") || strings.Contains(s, "\n# malicious") || strings.Contains(s, "[click]") {
		t.Fatal("unescaped network content", s)
	}
}
