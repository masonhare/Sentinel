package collect

import (
	"testing"
)

func TestDeviceMapperDefaults(t *testing.T) {
	mapper := NewDeviceMapper()

	// Default private IP classification (RFC 1918)
	if !mapper.IsLocal("192.168.1.100") {
		t.Errorf("expected 192.168.1.100 to be local")
	}
	if !mapper.IsLocal("10.0.0.5") {
		t.Errorf("expected 10.0.0.5 to be local")
	}
	if !mapper.IsLocal("172.16.5.20") {
		t.Errorf("expected 172.16.5.20 to be local")
	}
	if !mapper.IsLocal("127.0.0.1") {
		t.Errorf("expected 127.0.0.1 to be local")
	}
	if mapper.IsLocal("8.8.8.8") {
		t.Errorf("expected 8.8.8.8 to be remote")
	}
	if mapper.IsLocal("invalid-ip") {
		t.Errorf("expected invalid-ip to be non-local")
	}
}

func TestDeviceMapperCustomSubnets(t *testing.T) {
	mapper := NewDeviceMapper()
	if err := mapper.AddLocalSubnet("10.200.0.0/16"); err != nil {
		t.Fatalf("AddLocalSubnet returned error: %v", err)
	}

	if !mapper.IsLocal("10.200.1.5") {
		t.Errorf("expected 10.200.1.5 to be local")
	}
	if mapper.IsLocal("192.168.1.1") {
		t.Errorf("expected 192.168.1.1 to be non-local once custom subnets are set")
	}

	if err := mapper.AddLocalSubnet("invalid-cidr"); err == nil {
		t.Errorf("expected error on invalid CIDR")
	}
}

func TestDeviceMapperResolution(t *testing.T) {
	mapper := NewDeviceMapper()
	mapper.MapIP("192.168.1.10", "laptop-a")
	mapper.MapMAC("AA:BB:CC:DD:EE:FF", "camera-front")

	// IP resolution
	if resolved := mapper.ResolveDevice("192.168.1.10", ""); resolved != "laptop-a" {
		t.Errorf("expected laptop-a, got %q", resolved)
	}

	// MAC resolution (case-insensitive)
	if resolved := mapper.ResolveDevice("", "aa:bb:cc:dd:ee:ff"); resolved != "camera-front" {
		t.Errorf("expected camera-front, got %q", resolved)
	}

	// MAC takes precedence when provided
	if resolved := mapper.ResolveDevice("192.168.1.99", "AA:BB:CC:DD:EE:FF"); resolved != "camera-front" {
		t.Errorf("expected camera-front, got %q", resolved)
	}

	// Unmapped IP falls back to IP string
	if resolved := mapper.ResolveDevice("192.168.1.55", ""); resolved != "192.168.1.55" {
		t.Errorf("expected 192.168.1.55, got %q", resolved)
	}

	// Empty falls back to unknown-device
	if resolved := mapper.ResolveDevice("", ""); resolved != "unknown-device" {
		t.Errorf("expected unknown-device, got %q", resolved)
	}
}
