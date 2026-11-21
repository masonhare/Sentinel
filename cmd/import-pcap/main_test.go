package main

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
	"testing"
	"time"

	"project-sentinel/internal/store"
)

type brokenImportOutput struct{ err error }

func (w brokenImportOutput) Write([]byte) (int, error) { return 0, w.err }

func TestImportPropagatesOutputFailure(t *testing.T) {
	t.Setenv("SENTINEL_DATABASE_PATH", "")
	failure := errors.New("output pipe closed")
	packet := makeSampleTCPPacket(net.ParseIP("192.168.4.30"), net.ParseIP("203.0.113.2"), 50000, 443, 10)
	for _, packets := range [][][]byte{nil, {packet}} {
		path := writeSyntheticPCAPFile(t, binary.LittleEndian, false, 1, packets, nil)
		if err := run(context.Background(), []string{"-file", path}, brokenImportOutput{failure}, io.Discard); !errors.Is(err, failure) {
			t.Fatalf("output failure was lost: %v", err)
		}
	}
}

func writeSyntheticPCAPFile(t *testing.T, endian binary.ByteOrder, isNano bool, linkType uint32, packets [][]byte, packetTimes []time.Time) string {
	t.Helper()
	var buf bytes.Buffer

	var magic uint32
	if isNano {
		magic = 0xa1b23c4d
	} else {
		magic = 0xa1b2c3d4
	}

	_ = binary.Write(&buf, endian, magic)
	_ = binary.Write(&buf, endian, uint16(2))
	_ = binary.Write(&buf, endian, uint16(4))
	_ = binary.Write(&buf, endian, int32(0))
	_ = binary.Write(&buf, endian, uint32(0))
	_ = binary.Write(&buf, endian, uint32(65535))
	_ = binary.Write(&buf, endian, linkType)

	for i, pkt := range packets {
		pktTime := time.Date(2026, 9, 21, 9, 0, 0, 0, time.UTC)
		if i < len(packetTimes) {
			pktTime = packetTimes[i]
		}
		sec := uint32(pktTime.Unix())
		var subsec uint32
		if isNano {
			subsec = uint32(pktTime.Nanosecond())
		} else {
			subsec = uint32(pktTime.Nanosecond() / 1000)
		}
		_ = binary.Write(&buf, endian, sec)
		_ = binary.Write(&buf, endian, subsec)
		_ = binary.Write(&buf, endian, uint32(len(pkt)))
		_ = binary.Write(&buf, endian, uint32(len(pkt)))
		buf.Write(pkt)
	}

	tmpDir := t.TempDir()
	pcapPath := filepath.Join(tmpDir, "test.pcap")
	if err := os.WriteFile(pcapPath, buf.Bytes(), 0600); err != nil {
		t.Fatalf("write synthetic pcap: %v", err)
	}
	return pcapPath
}

func makeSampleTCPPacket(srcIP, dstIP net.IP, srcPort, dstPort uint16, payloadLen int) []byte {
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

func TestRunMissingFileFlag(t *testing.T) {
	t.Setenv("SENTINEL_DATABASE_PATH", "")
	var stdout, stderr bytes.Buffer
	err := run(context.Background(), []string{}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected error when -file flag is missing")
	}
	if !strings.Contains(err.Error(), "flag -file is required") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestRunHelpFlag(t *testing.T) {
	t.Setenv("SENTINEL_DATABASE_PATH", "")
	var stdout, stderr bytes.Buffer
	err := run(context.Background(), []string{"-help"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("expected nil for -help, got %v", err)
	}
}

func TestRunNonexistentFile(t *testing.T) {
	t.Setenv("SENTINEL_DATABASE_PATH", "")
	var stdout, stderr bytes.Buffer
	err := run(context.Background(), []string{"-file", "nonexistent_file_xyz.pcap"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected error for nonexistent file")
	}
	if !strings.Contains(err.Error(), "open pcap file") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestRunEmptyCaptureZeroBytes(t *testing.T) {
	t.Setenv("SENTINEL_DATABASE_PATH", "")
	emptyFile := filepath.Join(t.TempDir(), "empty.pcap")
	if err := os.WriteFile(emptyFile, []byte{}, 0600); err != nil {
		t.Fatalf("create empty file: %v", err)
	}

	var stdout, stderr bytes.Buffer
	err := run(context.Background(), []string{"-file", emptyFile}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("expected nil error on empty capture, got: %v", err)
	}

	out := stdout.String()
	if !strings.Contains(out, "no observations collected") {
		t.Errorf("expected 'no observations collected', got: %q", out)
	}
}

func TestRunEmptyCaptureHeaderOnly(t *testing.T) {
	t.Setenv("SENTINEL_DATABASE_PATH", "")
	headerOnlyFile := writeSyntheticPCAPFile(t, binary.LittleEndian, false, 1, nil, nil)

	var stdout, stderr bytes.Buffer
	err := run(context.Background(), []string{"-file", headerOnlyFile}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("expected nil error on header-only capture, got: %v", err)
	}

	out := stdout.String()
	if !strings.Contains(out, "no observations collected") {
		t.Errorf("expected 'no observations collected', got: %q", out)
	}
}

func TestRunCorruptFiles(t *testing.T) {
	t.Setenv("SENTINEL_DATABASE_PATH", "")
	tests := []struct {
		name        string
		data        []byte
		errContains string
	}{
		{
			name:        "truncated header",
			data:        []byte{0xd4, 0xc3, 0xb2, 0xa1, 0x02, 0x00},
			errContains: "truncated pcap global header",
		},
		{
			name:        "corrupt magic bytes",
			data:        append([]byte{0x12, 0x34, 0x56, 0x78}, make([]byte, 20)...),
			errContains: "unsupported pcap magic bytes",
		},
		{
			name:        "pcapng format",
			data:        append([]byte{0x0a, 0x0d, 0x0d, 0x0a}, make([]byte, 20)...),
			errContains: "pcapng format is not supported",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("SENTINEL_DATABASE_PATH", "")
			path := filepath.Join(t.TempDir(), "corrupt.pcap")
			if err := os.WriteFile(path, tc.data, 0600); err != nil {
				t.Fatalf("write file: %v", err)
			}
			var stdout, stderr bytes.Buffer
			err := run(context.Background(), []string{"-file", path}, &stdout, &stderr)
			if err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
			if !strings.Contains(err.Error(), tc.errContains) {
				t.Errorf("expected error containing %q, got: %v", tc.errContains, err)
			}
		})
	}
}

func TestRunMemorySuccess(t *testing.T) {
	t.Setenv("SENTINEL_DATABASE_PATH", "")
	pkt := makeSampleTCPPacket(net.ParseIP("192.168.1.50"), net.ParseIP("93.184.216.34"), 54321, 443, 100)
	pcapFile := writeSyntheticPCAPFile(t, binary.LittleEndian, false, 1, [][]byte{pkt}, nil)

	var stdout, stderr bytes.Buffer
	err := run(context.Background(), []string{"-file", pcapFile}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}

	out := stdout.String()
	if !strings.Contains(out, "warning: no database path configured (SENTINEL_DATABASE_PATH); results are not durable") {
		t.Errorf("expected warning about durability, got: %s", out)
	}
	if !strings.Contains(out, "parsed 1 observation(s)") {
		t.Errorf("expected parsed count, got: %s", out)
	}
	if !strings.Contains(out, "192.168.1.50") || !strings.Contains(out, "93.184.216.34") {
		t.Errorf("expected endpoints in output, got: %s", out)
	}
}

func TestRunSQLitePersistenceWithFlag(t *testing.T) {
	t.Setenv("SENTINEL_DATABASE_PATH", "")
	pkt1 := makeSampleTCPPacket(net.ParseIP("192.168.1.50"), net.ParseIP("93.184.216.34"), 54321, 443, 100)
	pkt2 := makeSampleTCPPacket(net.ParseIP("192.168.1.50"), net.ParseIP("1.1.1.1"), 54322, 53, 50)
	pcapFile := writeSyntheticPCAPFile(t, binary.LittleEndian, false, 1, [][]byte{pkt1, pkt2}, nil)

	dbPath := filepath.Join(t.TempDir(), "sentinel.db")

	var stdout, stderr bytes.Buffer
	err := run(context.Background(), []string{
		"-file", pcapFile,
		"-db", dbPath,
	}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}

	out := stdout.String()
	if strings.Contains(out, "warning: no database path configured") {
		t.Errorf("should not contain warning when db is configured, got: %s", out)
	}
	if !strings.Contains(out, "imported 2 observation(s)") {
		t.Errorf("expected imported 2 observations, got: %s", out)
	}
	if !strings.Contains(out, dbPath) {
		t.Errorf("expected db path in output, got: %s", out)
	}

	// Verify persistence in SQLite
	obsStore, err := store.OpenSQLiteObservationStore(context.Background(), dbPath)
	if err != nil {
		t.Fatalf("failed to open sqlite store: %v", err)
	}
	defer obsStore.Close()

	devices, err := obsStore.ListDevices(context.Background())
	if err != nil {
		t.Fatalf("ListDevices failed: %v", err)
	}
	if len(devices) != 1 || devices[0].DeviceID != "192.168.1.50" {
		t.Errorf("unexpected devices in sqlite: %+v", devices)
	}

	start := time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC)
	storedObs, err := obsStore.ListObservations(context.Background(), "192.168.1.50", start, end)
	if err != nil {
		t.Fatalf("ListObservations failed: %v", err)
	}
	if len(storedObs) != 2 {
		t.Errorf("expected 2 stored observations in sqlite, got %d", len(storedObs))
	}
}

func TestRunSQLitePersistenceWithEnvVar(t *testing.T) {
	pkt := makeSampleTCPPacket(net.ParseIP("192.168.1.50"), net.ParseIP("93.184.216.34"), 54321, 443, 100)
	pcapFile := writeSyntheticPCAPFile(t, binary.LittleEndian, false, 1, [][]byte{pkt}, nil)

	dbPath := filepath.Join(t.TempDir(), "env_sentinel.db")
	t.Setenv("SENTINEL_DATABASE_PATH", dbPath)

	var stdout, stderr bytes.Buffer
	err := run(context.Background(), []string{"-file", pcapFile}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}

	out := stdout.String()
	if !strings.Contains(out, "imported 1 observation(s)") {
		t.Errorf("expected imported 1 observation, got: %s", out)
	}

	// Verify persistence
	obsStore, err := store.OpenSQLiteObservationStore(context.Background(), dbPath)
	if err != nil {
		t.Fatalf("open sqlite store: %v", err)
	}
	defer obsStore.Close()

	devices, err := obsStore.ListDevices(context.Background())
	if err != nil {
		t.Fatalf("ListDevices failed: %v", err)
	}
	if len(devices) != 1 {
		t.Errorf("expected 1 device, got %d", len(devices))
	}
}

func TestRunMapperOptions(t *testing.T) {
	t.Setenv("SENTINEL_DATABASE_PATH", "")
	pkt1 := makeSampleTCPPacket(net.ParseIP("10.0.0.50"), net.ParseIP("93.184.216.34"), 54321, 443, 100)
	pkt2 := makeSampleTCPPacket(net.ParseIP("10.0.0.60"), net.ParseIP("93.184.216.34"), 54322, 443, 200)
	pcapFile := writeSyntheticPCAPFile(t, binary.LittleEndian, false, 1, [][]byte{pkt1, pkt2}, nil)

	var stdout, stderr bytes.Buffer
	err := run(context.Background(), []string{
		"-file", pcapFile,
		"-subnet", "10.0.0.0/24",
		"-ip-map", "10.0.0.50=laptop-a,10.0.0.60=iot-thermostat",
	}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}

	out := stdout.String()
	if !strings.Contains(out, "laptop-a") {
		t.Errorf("expected laptop-a in output, got: %s", out)
	}
	if !strings.Contains(out, "iot-thermostat") {
		t.Errorf("expected iot-thermostat in output, got: %s", out)
	}
	if !strings.Contains(out, "parsed 2 observation(s) across 2 device(s)") {
		t.Errorf("expected 2 devices parsed, got: %s", out)
	}
}

func TestRunInvalidMapperOptions(t *testing.T) {
	t.Setenv("SENTINEL_DATABASE_PATH", "")
	dummyPcap := writeSyntheticPCAPFile(t, binary.LittleEndian, false, 1, nil, nil)

	tests := []struct {
		name        string
		args        []string
		errContains string
	}{
		{
			name:        "invalid subnet",
			args:        []string{"-file", dummyPcap, "-subnet", "invalid-subnet"},
			errContains: "invalid subnet CIDR",
		},
		{
			name:        "invalid ip map missing equals",
			args:        []string{"-file", dummyPcap, "-ip-map", "no_equals_here"},
			errContains: "invalid IP mapping",
		},
		{
			name:        "invalid ip map bad ip",
			args:        []string{"-file", dummyPcap, "-ip-map", "not-an-ip=laptop-a"},
			errContains: "not a valid IP address",
		},
		{
			name:        "invalid mac map format",
			args:        []string{"-file", dummyPcap, "-mac-map", "bad-mac"},
			errContains: "invalid MAC mapping",
		},
		{
			name:        "invalid mac address",
			args:        []string{"-file", dummyPcap, "-mac-map", "zz:zz:zz=laptop-a"},
			errContains: "invalid MAC",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("SENTINEL_DATABASE_PATH", "")
			var stdout, stderr bytes.Buffer
			err := run(context.Background(), tc.args, &stdout, &stderr)
			if err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
			if !strings.Contains(err.Error(), tc.errContains) {
				t.Errorf("expected error containing %q, got: %v", tc.errContains, err)
			}
		})
	}
}

func TestRepeatedPCAPImportAfterReopen(t *testing.T) {
	ctx := context.Background()
	pkt := makeSampleTCPPacket(net.ParseIP("192.168.1.50"), net.ParseIP("93.184.216.34"), 54321, 443, 100)
	path := writeSyntheticPCAPFile(t, binary.LittleEndian, false, 1, [][]byte{pkt}, nil)
	dbPath := filepath.Join(t.TempDir(), "import.db")
	for i := 0; i < 2; i++ {
		var out, stderr bytes.Buffer
		if err := run(ctx, []string{"-file", path, "-db", dbPath}, &out, &stderr); err != nil {
			t.Fatal(err)
		}
	}
	db, err := store.OpenSQLiteObservationStore(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	devices, err := db.ListDevices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].TotalConnections != 1 || devices[0].TotalBytes != int64(len(pkt)) {
		t.Fatalf("reimport inflated traffic: %+v", devices)
	}
}
