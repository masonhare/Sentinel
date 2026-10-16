package httpapi

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"project-sentinel/internal/core"
)

func TestAnnotationAPI(t *testing.T) {
	for _, target := range createTestChangeStores(t) {
		t.Run(target.name, func(t *testing.T) {
			ctx := context.Background()
			c, err := core.NewBehavioralChange("notes", "device", "new destination", core.RiskMedium, []core.Observation{{DeviceID: "device", Destination: "example.net", Protocol: "https", ObservedAt: time.Now().UTC()}}, time.Now().UTC())
			if err != nil {
				t.Fatal(err)
			}
			if err := target.store.Save(ctx, c); err != nil {
				t.Fatal(err)
			}
			server, _ := New(8080, time.Second, nil)
			server.RegisterChanges(target.store)
			server.RegisterTriage(target.store)
			patch := func(body string) *httptest.ResponseRecorder {
				t.Helper()
				r := httptest.NewRequest("PATCH", "/api/changes/notes", strings.NewReader(body))
				r.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				server.Handler().ServeHTTP(w, r)
				return w
			}
			for _, body := range []string{`{"notes":"Expected backup","reviewedBy":"Mason"}`, `{"status":"explained","notes":"Confirmed backup"}`} {
				w := patch(body)
				if w.Code != 200 {
					t.Fatalf("%d %s", w.Code, w.Body)
				}
				var fields map[string]json.RawMessage
				if err := json.Unmarshal(w.Body.Bytes(), &fields); err != nil {
					t.Fatal(err)
				}
				for _, field := range []string{"notes", "reviewedBy", "notesUpdatedAt"} {
					if _, ok := fields[field]; !ok {
						t.Fatal("missing camelCase field", field)
					}
				}
				get := httptest.NewRecorder()
				server.Handler().ServeHTTP(get, httptest.NewRequest("GET", "/api/changes/notes", nil))
				if get.Body.String() != w.Body.String() {
					t.Fatal("GET differs from PATCH")
				}
			}
			list := httptest.NewRecorder()
			server.Handler().ServeHTTP(list, httptest.NewRequest("GET", "/api/changes", nil))
			var findings []changeResponse
			if err := json.Unmarshal(list.Body.Bytes(), &findings); err != nil || len(findings) != 1 || findings[0].Notes != "Confirmed backup" || findings[0].ReviewedBy != "Mason" || findings[0].NotesUpdatedAt == nil {
				t.Fatalf("bad list %s", list.Body)
			}
			before, _ := target.store.Get(ctx, c.ID)
			for _, body := range []string{`{}`, `null`, `[]`, `{"notes":null}`, `{"reviewedBy":null}`, `{"status":null}`, `{"notes":3}`, `{"notes":"a","extra":"x"}`, `{"status":"detected","notes":"x"}`, `{"notes":"x"} {}`, `{"notes":"` + strings.Repeat("a", core.MaxNotesLength+1) + `"}`, `{"reviewedBy":"` + strings.Repeat("a", core.MaxReviewedByLength+1) + `"}`} {
				w := patch(body)
				if w.Code != 400 {
					t.Fatalf("wanted 400, got %d: %s", w.Code, w.Body)
				}
			}
			after, _ := target.store.Get(ctx, c.ID)
			if after.UpdatedAt != before.UpdatedAt || after.Notes != before.Notes || after.Status != before.Status {
				t.Fatal("invalid request mutated finding")
			}
			// Escaped multibyte notes at the character limit fit the request size limit.
			maximum := strings.Repeat("界", core.MaxNotesLength)
			body, _ := json.Marshal(map[string]string{"notes": maximum})
			if w := patch(string(body)); w.Code != 200 {
				t.Fatalf("maximum length rejected: %s", w.Body)
			}
			if w := patch(`{"notes":"","reviewedBy":""}`); w.Code != 200 {
				t.Fatal(w.Body)
			}
			got, _ := target.store.Get(ctx, c.ID)
			if got.Notes != "" || got.ReviewedBy != "" || got.Status != core.StatusExplained || got.NotesUpdatedAt.IsZero() {
				t.Fatal("clear failed")
			}
		})
	}
}
