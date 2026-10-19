package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"project-sentinel/internal/discovery"
	"project-sentinel/internal/httpapi"
	"project-sentinel/internal/learning"
	"project-sentinel/internal/store"
	"testing"
	"time"
)

func TestActiveDiscoveryDoesNotFabricateTraffic(t *testing.T) {
	ctx := context.Background()
	observations := store.NewObservationMemoryStore()
	service, err := learning.New(ctx, "", observations, store.NewBaselineMemoryStore())
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	at := time.Now().UTC()
	service.Identity("192.168.1.55", "00:00:0c:12:34:56", at)
	if err = service.Enrich(ctx, discovery.Evidence{IP: "192.168.1.55", Reachable: true, Checked: at, Name: "printer.local", Source: "mdns-query", Fingerprint: discovery.Fingerprint{Engine: "native", Model: "Example printer"}}); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	httpapi.DevicesHandler(observations, nil, service)(rec, httptest.NewRequest("GET", "/api/devices", nil))
	var devices []httpapi.DeviceResponse
	if err = json.Unmarshal(rec.Body.Bytes(), &devices); err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].TotalBytes != 0 || devices[0].TotalConnections != 0 || devices[0].InventorySource != "active discovery" || devices[0].Fingerprint.Model != "Example printer" {
		t.Fatalf("invalid inventory: %+v", devices)
	}
	traffic, _ := observations.ListDevices(ctx)
	if len(traffic) != 0 {
		t.Fatal("discovery created traffic history")
	}
}
