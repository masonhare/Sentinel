package learning

import (
	"context"
	"path/filepath"
	"project-sentinel/internal/discovery"
	"project-sentinel/internal/store"
	"testing"
	"time"
)

func TestDiscoveryEvidencePersistsWithoutCreatingTrainingTraffic(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "discovery-only.db")
	o, b := store.NewObservationMemoryStore(), store.NewBaselineMemoryStore()
	s, err := New(ctx, path, o, b)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC()
	e := discovery.Evidence{IP: "10.2.3.4", Name: "printer.local", Source: "multicast-dns", Reachable: true, PresenceChecked: true, Checked: at, Fingerprint: discovery.Fingerprint{Engine: "native", Model: "Advertised printer model"}}
	if err := s.Enrich(ctx, e); err != nil {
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
	p := s.DeviceProfile(e.IP)
	if !p.DiscoveredAt.Equal(at) || !p.Checked.Equal(at) || p.NameSource != e.Source || p.Fingerprint.Model != e.Fingerprint.Model {
		t.Fatalf("discovery evidence lost after restart: %+v", p)
	}
	rows, err := o.ListDevices(ctx)
	if err != nil || len(rows) != 0 {
		t.Fatalf("discovery injected traffic samples: %+v %v", rows, err)
	}
	if _, err := b.GetCurrent(ctx, e.IP); err == nil {
		t.Fatal("discovery alone created a baseline")
	}
}

func TestPartialServiceResponsePreservesIdentifiedTypeAfterRestart(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "partial-identity.db")
	o, b := store.NewObservationMemoryStore(), store.NewBaselineMemoryStore()
	s, err := New(ctx, path, o, b)
	if err != nil {
		t.Fatal(err)
	}
	for i, ads := range [][]discovery.Advertisement{
		{{Service: "_device-info._tcp.local", Model: "MacBookPro18,3"}, {Service: "_airplay._tcp.local"}},
		{{Service: "_airplay._tcp.local"}},
	} {
		if err = s.Enrich(ctx, discovery.Evidence{IP: "10.24.5.6", MAC: "00:11:22:33:44:55", Checked: time.Now().Add(time.Duration(i) * time.Second), Fingerprint: discovery.Fingerprint{Engine: "native", Advertisements: ads}}); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = New(ctx, path, o, b)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	f := s.DeviceProfile("10.24.5.6").Fingerprint
	if got := discovery.Classify("generic.local", f, nil, ""); got.Category != "Laptop" {
		t.Fatalf("partial reply erased persisted classification: %+v", got)
	}
}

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
