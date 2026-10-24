package collect

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

func TestFlowLogCollectorJSON(t *testing.T) {
	jsonLines := `
{"deviceId": "laptop-a", "destination": "updates.example.net", "protocol": "https", "bytes": 1000, "connections": 2, "timestamp": "2026-09-21T09:15:00Z"}
{"src_ip": "192.168.1.50", "dst_ip": "updates.example.net", "proto": "https", "bytes": 2500, "packets": 3, "timestamp": "2026-09-21T09:20:00Z"}
{"deviceId": "camera-front", "destination": "video.example.net", "protocol": "rtsp", "bytes": 50000, "connections": 1, "timestamp": "2026-09-21T09:30:00Z"}
`
	mapper := NewDeviceMapper()
	mapper.MapIP("192.168.1.50", "laptop-a")

	collector := NewFlowLogCollectorFromReader(
		strings.NewReader(strings.TrimSpace(jsonLines)),
		WithFlowFormat(FormatJSON),
		WithFlowDeviceMapper(mapper),
	)

	obs, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatalf("Collect failed: %v", err)
	}

	if len(obs) != 3 {
		t.Fatalf("expected 3 timestamp-preserving observations, got %d", len(obs))
	}

	// 1st: camera-front
	if obs[0].DeviceID != "camera-front" || obs[0].Destination != "video.example.net" || obs[0].Protocol != "rtsp" {
		t.Errorf("unexpected obs[0]: %+v", obs[0])
	}
	if obs[0].Bytes != 50000 || obs[0].Connections != 1 {
		t.Errorf("unexpected obs[0] metrics: %+v", obs[0])
	}

	if obs[1].DeviceID != "laptop-a" || obs[2].DeviceID != "laptop-a" || obs[1].Bytes != 1000 || obs[2].Bytes != 2500 || obs[1].Connections != 2 || obs[2].Connections != 3 {
		t.Fatalf("lost flow metrics: %+v", obs)
	}
	if !obs[1].ObservedAt.Equal(time.Date(2026, 9, 21, 9, 15, 0, 0, time.UTC)) || !obs[2].ObservedAt.Equal(time.Date(2026, 9, 21, 9, 20, 0, 0, time.UTC)) {
		t.Fatalf("lost timestamps: %+v", obs)
	}

}

func TestFlowLogCollectorCSV(t *testing.T) {
	csvData := `device_id,destination,protocol,bytes,connections,timestamp
printer-office,updates.example.net,https,12000,2,2026-09-21T10:00:00Z
printer-office,updates.example.net,https,8000,1,2026-09-21T10:05:00Z
`
	collector := NewFlowLogCollectorFromReader(
		strings.NewReader(csvData),
		WithFlowFormat(FormatCSV),
	)

	obs, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatalf("CSV Collect failed: %v", err)
	}

	if len(obs) != 2 {
		t.Fatalf("expected 2 timestamp-preserving observations, got %d", len(obs))
	}

	if obs[0].DeviceID != "printer-office" || obs[0].Destination != "updates.example.net" {
		t.Errorf("unexpected device/dst: %+v", obs[0])
	}
	if obs[0].Bytes != 12000 || obs[1].Bytes != 8000 || obs[0].Connections != 2 || obs[1].Connections != 1 {
		t.Errorf("expected 20000 bytes and 3 connections, got %+v", obs[0])
	}
}

func buildNetFlowV5Packet(records []netFlowV5TestRecord) []byte {
	var buf bytes.Buffer
	// Header: 24 bytes
	_ = binary.Write(&buf, binary.BigEndian, uint16(5))            // Version = 5
	_ = binary.Write(&buf, binary.BigEndian, uint16(len(records))) // Count
	_ = binary.Write(&buf, binary.BigEndian, uint32(100000))       // SysUptime
	_ = binary.Write(&buf, binary.BigEndian, uint32(1790000000))   // UnixSecs
	_ = binary.Write(&buf, binary.BigEndian, uint32(0))            // UnixNsecs
	_ = binary.Write(&buf, binary.BigEndian, uint32(1))            // FlowSequence
	_ = binary.Write(&buf, binary.BigEndian, uint8(0))             // EngineType
	_ = binary.Write(&buf, binary.BigEndian, uint8(0))             // EngineID
	_ = binary.Write(&buf, binary.BigEndian, uint16(0))            // SamplingInterval

	for _, r := range records {
		rec := make([]byte, 48)
		copy(rec[0:4], r.srcIP.To4())
		copy(rec[4:8], r.dstIP.To4())
		binary.BigEndian.PutUint32(rec[16:20], r.packets)
		binary.BigEndian.PutUint32(rec[20:24], r.octets)
		binary.BigEndian.PutUint16(rec[32:34], r.srcPort)
		binary.BigEndian.PutUint16(rec[34:36], r.dstPort)
		rec[38] = r.proto
		buf.Write(rec)
	}
	return buf.Bytes()
}

type netFlowV5TestRecord struct {
	srcIP   net.IP
	dstIP   net.IP
	packets uint32
	octets  uint32
	srcPort uint16
	dstPort uint16
	proto   uint8
}

func TestFlowLogCollectorNetFlowV5(t *testing.T) {
	srcIP := net.ParseIP("192.168.1.15")
	dstIP := net.ParseIP("93.184.216.34")

	nfData := buildNetFlowV5Packet([]netFlowV5TestRecord{
		{
			srcIP:   srcIP,
			dstIP:   dstIP,
			packets: 10,
			octets:  15000,
			srcPort: 45000,
			dstPort: 443,
			proto:   protoTCP,
		},
	})

	mapper := NewDeviceMapper()
	mapper.MapIP("192.168.1.15", "work-laptop")

	collector := NewFlowLogCollectorFromReader(
		bytes.NewReader(nfData),
		WithFlowFormat(FormatNetFlowV5),
		WithFlowDeviceMapper(mapper),
	)

	obs, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatalf("NetFlow v5 Collect failed: %v", err)
	}

	if len(obs) != 1 {
		t.Fatalf("expected 1 observation, got %d", len(obs))
	}
	if obs[0].DeviceID != "work-laptop" {
		t.Errorf("expected work-laptop, got %s", obs[0].DeviceID)
	}
	if obs[0].Destination != "93.184.216.34" {
		t.Errorf("expected 93.184.216.34, got %s", obs[0].Destination)
	}
	if obs[0].Protocol != "https" {
		t.Errorf("expected https, got %s", obs[0].Protocol)
	}
	if obs[0].Bytes != 15000 || obs[0].Connections != 10 {
		t.Errorf("unexpected metrics: %+v", obs[0])
	}
}

func TestFlowLogCollectorAutoFormat(t *testing.T) {
	// Auto detect JSON
	jsonStr := `{"deviceId":"laptop-a","destination":"example.com","protocol":"https","bytes":500,"connections":1,"timestamp":"2026-09-21T09:00:00Z"}`
	c1 := NewFlowLogCollectorFromReader(strings.NewReader(jsonStr), WithFlowFormat(FormatAuto))
	obs1, err := c1.Collect(context.Background())
	if err != nil || len(obs1) != 1 {
		t.Fatalf("auto JSON failed: err=%v, len=%d", err, len(obs1))
	}

	// Auto detect CSV
	csvStr := "deviceId,destination,protocol,bytes,connections,timestamp\nlaptop-a,example.com,https,500,1,2026-09-21T09:00:00Z"
	c2 := NewFlowLogCollectorFromReader(strings.NewReader(csvStr), WithFlowFormat(FormatAuto))
	obs2, err := c2.Collect(context.Background())
	if err != nil || len(obs2) != 1 {
		t.Fatalf("auto CSV failed: err=%v, len=%d", err, len(obs2))
	}
}

func TestFlowLogCollectorErrors(t *testing.T) {
	// Empty reader
	cEmpty := NewFlowLogCollectorFromReader(strings.NewReader(""))
	_, err := cEmpty.Collect(context.Background())
	if !errors.Is(err, ErrNoObservations) {
		t.Errorf("expected ErrNoObservations on empty, got %v", err)
	}

	// Context cancellation
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cCancel := NewFlowLogCollectorFromReader(strings.NewReader("test"))
	_, err = cCancel.Collect(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}

	// Nil provider
	cNil := NewFlowLogCollector(nil)
	_, err = cNil.Collect(context.Background())
	if err == nil {
		t.Errorf("expected error for nil provider")
	}
}

func TestFlowRejectsMissingOrInvalidCaptureTime(t *testing.T) {
	for _, data := range []string{
		`{"deviceId":"a","destination":"example.net","timestamp":"bad"}`,
		`{"deviceId":"a","destination":"example.net"}`,
		"device_id,destination,timestamp\na,example.net,bad\n",
		"device_id,destination\na,example.net\n",
	} {
		_, err := NewFlowLogCollectorFromReader(strings.NewReader(data)).Collect(context.Background())
		if err == nil || !strings.Contains(err.Error(), "timestamp") {
			t.Fatalf("expected timestamp error, got %v", err)
		}
	}
}

func TestFlowLogCollector_ExcludesExternalIPDevices(t *testing.T) {
	mapper := NewDeviceMapper()
	dev, dst := attributeIPEndpoints(mapper, "8.8.8.8", "1.1.1.1")
	if dev != "" || dst != "" {
		t.Fatalf("expected empty attribution for external IPs, got dev=%q, dst=%q", dev, dst)
	}
}
