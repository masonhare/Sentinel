package collect

import (
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"project-sentinel/internal/core"
	"testing"
	"time"
)

func TestResetBoundaryRejectsOldPacketsAndMetadata(t *testing.T) {
	cutoff := time.Date(2026, 10, 19, 12, 0, 1, 0, time.UTC)
	packet := makeEthernetIPv4TCP(net.ParseIP("192.168.1.5"), net.ParseIP("8.8.8.8"), 50000, 443, 100)
	data := buildSyntheticPCAP(binary.LittleEndian, false, linkTypeEthernet, [][]byte{packet, packet, packet}, []time.Time{cutoff.Add(-time.Second), cutoff.Add(-time.Millisecond), cutoff})
	c := NewPacketCollector(nil)
	c.timeBuckets = true
	c.resetAfter.Store(cutoff.UnixNano())
	metadataCount := 0
	c.observer = func(PacketContext) { metadataCount++ }
	var items []core.Observation
	if err := c.streamInternal(context.Background(), bytes.NewReader(data), time.Hour, false, 100, func(_ context.Context, obs []core.Observation) error { items = append(items, obs...); return nil }); err != nil {
		t.Fatal(err)
	}
	if metadataCount != 1 || len(items) != 1 || items[0].Connections != 1 || items[0].ObservedAt.Before(cutoff) {
		t.Fatal("pre-reset packets leaked", metadataCount, items)
	}
}
