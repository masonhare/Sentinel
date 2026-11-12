package collect_test

import (
	"context"
	"os"
	"project-sentinel/internal/collect"
	"testing"
)

// Only runs when explicitly requested with the verifier's filtered loopback capture.
func TestPhysicalLoopbackCapture(t *testing.T) {
	path := os.Getenv("SENTINEL_TEST_PCAP")
	if path == "" {
		t.Skip("requires check-live.mjs --capture")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	mapper := collect.NewDeviceMapper()
	if err = mapper.AddLocalSubnet("127.0.0.0/8"); err != nil {
		t.Fatal(err)
	}
	reader := collect.NewPacketCollectorFromReader(f, collect.WithDeviceMapper(mapper))
	items, err := reader.Collect(context.Background())
	if err != nil || len(items) == 0 {
		t.Fatalf("physical packets not decoded: %v %v", items, err)
	}
	var total int64
	for _, o := range items {
		if o.DeviceID != "127.0.0.1" || o.Destination != "127.0.0.1" {
			t.Fatalf("unexpected traffic escaped port filter: %+v", o)
		}
		total += o.Bytes
	}
	if total <= 0 {
		t.Fatal("captured traffic volume is empty")
	}
	t.Logf("Decoded %d observations, %d captured bytes from a real loopback HTTP exchange", len(items), total)
}
