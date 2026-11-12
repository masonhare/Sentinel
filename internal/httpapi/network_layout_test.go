package httpapi

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"project-sentinel/internal/core"
	"project-sentinel/internal/discovery"
	"project-sentinel/internal/learning"
	"project-sentinel/internal/store"
	"testing"
	"time"
)

func TestIdentityAndPresenceAcrossNetworkLayouts(t *testing.T) {
	for _, ip := range []string{"192.168.47.19", "10.18.2.31", "172.23.9.58", "fd42:1234::19"} {
		t.Run(ip, func(t *testing.T) {
			ctx := context.Background()
			o := store.NewObservationMemoryStore()
			b := store.NewBaselineMemoryStore()
			s, err := learning.New(ctx, "", o, b)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			now := time.Now().UTC()
			if err = o.SaveObservations(ctx, []core.Observation{{DeviceID: ip, Destination: "peer", Protocol: "udp", Bytes: 10, ObservedAt: now.Add(-time.Hour)}}); err != nil {
				t.Fatal(err)
			}
			s.Identity(ip, "02:11:22:33:44:55", now)
			s.Hostname(ip, "unrecognized-name.local", "multicast-dns", now)
			api, _ := New(8080, time.Second, nil)
			api.RegisterDevices(o, store.NewChangeMemoryStore(), s)
			read := func() DeviceResponse {
				w := httptest.NewRecorder()
				api.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/api/devices", nil))
				var rows []DeviceResponse
				if err := json.Unmarshal(w.Body.Bytes(), &rows); err != nil || len(rows) != 1 {
					t.Fatalf("inventory %s %v", w.Body.String(), err)
				}
				return rows[0]
			}
			if err = s.Enrich(ctx, discovery.Evidence{IP: ip, Checked: now, PresenceChecked: true}); err != nil {
				t.Fatal(err)
			}
			first := read()
			if first.Status == "offline" || first.Status == "unreachable" || first.Identification.Category != "Unknown device" {
				t.Fatalf("unsupported inference %+v", first)
			}
			if err = s.Enrich(ctx, discovery.Evidence{IP: ip, Checked: now.Add(time.Second), PresenceChecked: true}); err != nil {
				t.Fatal(err)
			}
			if got := read(); got.Status != "unreachable" {
				t.Fatalf("failed probes must mean not responding, got %s", got.Status)
			}
			s.ObservedSource(ip, now.Add(2*time.Second))
			if got := read(); got.Status != "online" {
				t.Fatalf("actual source traffic did not restore presence: %+v", got)
			}
		})
	}
}
