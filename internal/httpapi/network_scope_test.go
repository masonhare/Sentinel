package httpapi

import (
	"context"
	"encoding/json"
	"net"
	"net/http/httptest"
	"project-sentinel/internal/core"
	"project-sentinel/internal/store"
	"testing"
	"time"
)

func TestScopedLiveInventoryAndCountsRetainRemoteEvidence(t *testing.T) {
	ctx := context.Background()
	o, b, c := store.NewObservationMemoryStore(), store.NewBaselineMemoryStore(), store.NewChangeMemoryStore()
	at := time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC)
	for _, id := range []string{"192.168.4.20", "8.8.8.8", "10.0.0.5", "0.0.0.0"} {
		obs := core.Observation{DeviceID: id, Destination: "1.1.1.1", Protocol: "https", Bytes: 100, Connections: 1, ObservedAt: at}
		if err := o.SaveObservations(ctx, []core.Observation{obs}); err != nil {
			t.Fatal(err)
		}
		finding, err := core.NewBehavioralChange("finding-"+id, id, "New destination", core.RiskMedium, []core.Observation{obs}, at)
		if err != nil {
			t.Fatal(err)
		}
		if err = c.Save(ctx, finding); err != nil {
			t.Fatal(err)
		}
	}
	server, _ := New(8080, time.Second, nil)
	_, prefix, _ := net.ParseCIDR("192.168.4.0/22")
	server.SetLANScope([]*net.IPNet{prefix})
	server.RegisterDevices(o, c)
	server.RegisterChanges(c)
	server.RegisterOverview(o, b, c)
	request := func(path string) []byte {
		rec := httptest.NewRecorder()
		server.Router.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != 200 {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		return rec.Body.Bytes()
	}
	var devices []DeviceResponse
	if err := json.Unmarshal(request("/api/devices"), &devices); err != nil || len(devices) != 1 || devices[0].DeviceID != "192.168.4.20" {
		t.Fatalf("off-LAN inventory: %+v %v", devices, err)
	}
	var findings []changeResponse
	if err := json.Unmarshal(request("/api/changes"), &findings); err != nil || len(findings) != 1 || findings[0].Evidence[0].Destination != "1.1.1.1" {
		t.Fatalf("lost remote peer or retained remote device: %+v %v", findings, err)
	}
	var report overviewResponse
	if err := json.Unmarshal(request("/api/overview?start=2026-10-19T00:00:00Z&end=2026-10-20T00:00:00Z"), &report); err != nil || report.KnownDevices != 1 || report.ObservedDevices != 1 || report.OpenChanges != 1 || report.TotalBytes != 100 {
		t.Fatalf("inconsistent counts: %+v %v", report, err)
	}
	full, err := c.Get(ctx, "finding-8.8.8.8")
	if err != nil || full.DeviceID != "8.8.8.8" {
		t.Fatal("scope deleted legacy history")
	}
}
