package app_test

import (
	"context"
	"encoding/binary"
	"net"
	"project-sentinel/internal/collect"
	"testing"
	"time"
)

func TestRouterFeedPersistsOnceAndReachesDetection(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cfg := testConfig()
	cfg.CollectorSource = "netflow"
	cfg.NetFlowListenAddr = "127.0.0.1:0"
	cfg.NetFlowExporterIP = "127.0.0.1"
	cfg.StreamFlushInterval = 20 * time.Millisecond
	a := newTestApp(t, cfg)
	listener := a.Collector().(*collect.NetFlowListener)
	if err := listener.Start(ctx); err != nil {
		t.Fatal(err)
	}
	conn, err := net.Dial("udp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	packet := make([]byte, 72)
	binary.BigEndian.PutUint16(packet[0:2], 5)
	binary.BigEndian.PutUint16(packet[2:4], 1)
	binary.BigEndian.PutUint32(packet[8:12], uint32(time.Now().Unix()))
	copy(packet[24:28], net.ParseIP("192.168.1.10").To4())
	copy(packet[28:32], net.ParseIP("8.8.8.8").To4())
	binary.BigEndian.PutUint32(packet[40:44], 5)
	binary.BigEndian.PutUint32(packet[44:48], 5000)
	binary.BigEndian.PutUint16(packet[58:60], 443)
	packet[62] = 6
	if _, err = conn.Write(packet); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for listener.Status().LastPersisted.IsZero() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	changes, err := a.RunCycle(ctx, time.Time{}, time.Time{}, time.Now().UTC())
	if err != nil || len(changes) != 1 {
		t.Fatalf("persisted router records not detected: %+v %v", changes, err)
	}
	devices, err := a.ObservationStore().ListDevices(ctx)
	if err != nil || len(devices) != 1 || devices[0].TotalBytes != 5000 {
		t.Fatalf("duplicate or missing ingestion: %+v %v", devices, err)
	}
}
