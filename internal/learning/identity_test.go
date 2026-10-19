package learning

import (
	"context"
	"path/filepath"
	"project-sentinel/internal/discovery"
	"project-sentinel/internal/store"
	"testing"
	"time"
)

func TestDeviceMetadataPersistenceAndConflictingMACs(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "identity.db")
	o, b := store.NewObservationMemoryStore(), store.NewBaselineMemoryStore()
	s, err := New(ctx, path, o, b)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC()
	s.Identity("192.168.1.55", "02:03:04:05:06:07", at)
	s.Hostname("192.168.1.55", "phone.local", "multicast-dns", at)
	if err := s.Heartbeat(ctx, "capture", at); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = New(ctx, path, o, b)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	name, macs, source := s.DeviceIdentity("192.168.1.55")
	if name != "phone.local" || len(macs) != 1 || source != "multicast-dns" {
		t.Fatalf("lost metadata: %s %v %s", name, macs, source)
	}
	macs[0] = "changed"
	s.Identity("192.168.1.55", "02:03:04:05:06:08", at.Add(time.Second))
	_, macs, _ = s.DeviceIdentity("192.168.1.55")
	if len(macs) != 2 || macs[0] != "02:03:04:05:06:07" {
		t.Fatalf("conflict history lost: %v", macs)
	}
}

func TestEnrichmentAndManualLabelsSurviveRestart(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "identity.db")
	o, b := store.NewObservationMemoryStore(), store.NewBaselineMemoryStore()
	s, err := New(ctx, path, o, b)
	if err != nil {
		t.Fatal(err)
	}
	s.Identity("192.168.1.55", "00:00:0c:12:34:56", time.Now())
	if err = s.Enrich(ctx, discovery.Evidence{IP: "192.168.1.55", Name: "printer.local", Source: "mdns-query", Label: "Possible printer", Ports: []int{631}, Checked: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err = s.Label(ctx, "192.168.1.55", "Office printer"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = New(ctx, path, o, b)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	name, _, source := s.DeviceIdentity("192.168.1.55")
	if name != "Office printer" || source != "manual" || len(s.DeviceProfile("192.168.1.55").Ports) != 1 {
		t.Fatal("identity did not persist")
	}
	if s.Label(ctx, "unknown", "label") == nil || s.Label(ctx, "192.168.1.55", "bad\nlabel") == nil {
		t.Fatal("invalid label accepted")
	}
	if err = s.Label(ctx, "192.168.1.55", ""); err != nil {
		t.Fatal(err)
	}
	name, _, source = s.DeviceIdentity("192.168.1.55")
	if name != "printer.local" || source != "mdns-query" {
		t.Fatal("discovered fallback lost")
	}
}

func TestPartialProbeKeepsObservedModelAndCategory(t *testing.T) {
	ctx := context.Background()
	s, err := New(ctx, "", store.NewObservationMemoryStore(), store.NewBaselineMemoryStore())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	first := discovery.Evidence{IP: "192.168.1.20", Name: "my-computer", Source: "local-host", Fingerprint: discovery.Fingerprint{Engine: "native", Model: "Test hardware model", LocalCategory: "Laptop"}}
	if err = s.Enrich(ctx, first); err != nil {
		t.Fatal(err)
	}
	if err = s.Enrich(ctx, discovery.Evidence{IP: first.IP, Fingerprint: discovery.Fingerprint{Engine: "native"}}); err != nil {
		t.Fatal(err)
	}
	s.Hostname(first.IP, "random-service.local", "multicast-dns", time.Now())
	p := s.DeviceProfile(first.IP)
	if p.Fingerprint.Model != "Test hardware model" || p.Fingerprint.LocalCategory != "Laptop" || p.Name != "my-computer" {
		t.Fatal("silent probe erased hardware evidence", p)
	}
}
