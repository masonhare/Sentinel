package collect

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"project-sentinel/internal/core"
)

func TestGrowingPCAPPartialWritesAndCancellation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "live.pcap")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	packets := [][]byte{
		makeEthernetIPv4TCP(net.ParseIP("192.168.1.50"), net.ParseIP("8.8.8.8"), 50000, 443, 100),
		makeEthernetIPv4TCP(net.ParseIP("192.168.1.50"), net.ParseIP("1.1.1.1"), 50001, 443, 200),
	}
	t0 := time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)
	data := buildSyntheticPCAP(binary.LittleEndian, false, linkTypeEthernet, packets, []time.Time{t0, t0.Add(time.Second)})
	batches := make(chan []core.Observation, 10)
	done := make(chan error, 1)
	c := NewPacketCollector(nil)
	go func() {
		done <- c.streamInternal(ctx, r, 10*time.Millisecond, true, 100, func(_ context.Context, obs []core.Observation) error { batches <- obs; return nil })
	}()
	write := func(data []byte) {
		t.Helper()
		if _, err := f.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	// Pause at EOF in the global header, packet header, and packet payload.
	firstEnd := 24 + 16 + len(packets[0])
	previous := 0
	for _, end := range []int{7, 24, 29, 40, 53, firstEnd} {
		write(data[previous:end])
		previous = end
		if end != firstEnd {
			time.Sleep(35 * time.Millisecond)
		}
	}
	var first []core.Observation
	select {
	case first = <-batches:
	case <-time.After(3 * time.Second):
		t.Fatal("first packet never flushed")
	}
	if len(first) != 1 || first[0].Destination != "8.8.8.8" || first[0].Bytes != int64(len(packets[0])) {
		t.Fatalf("first packet: %+v", first)
	}
	// After an idle EOF, append a different packet and verify it is not lost.
	time.Sleep(60 * time.Millisecond)
	write(data[firstEnd : firstEnd+5])
	time.Sleep(35 * time.Millisecond)
	write(data[firstEnd+5:])
	select {
	case second := <-batches:
		if len(second) != 1 || second[0].Destination != "1.1.1.1" || second[0].Bytes != int64(len(packets[1])) {
			t.Fatalf("second packet: %+v", second)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("appended packet never flushed")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("tail reader did not cancel")
	}
}

func TestGrowingPCAPCancelBeforeGlobalHeader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.pcap")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- NewPacketCollector(nil).streamInternal(ctx, f, time.Second, true, 10, nil) }()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("waiting for header did not cancel")
	}
}
