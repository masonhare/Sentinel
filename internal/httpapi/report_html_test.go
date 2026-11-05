package httpapi

import (
	"net/http/httptest"
	"project-sentinel/internal/store"
	"strings"
	"testing"
	"time"
)

func TestHTMLReportAndDigestStatusRespectReadAuth(t *testing.T) {
	s, _ := New(8080, time.Second, nil)
	s.RegisterReports(store.NewObservationMemoryStore(), store.NewBaselineMemoryStore(), store.NewChangeMemoryStore(), nil)
	s.RegisterDigest(nil)
	s.SetAuth(AuthConfig{Enabled: true, Token: "reader", RequireRead: true})
	for _, path := range []string{"/api/reports/summary?format=html", "/api/reports/digest"} {
		for _, auth := range []bool{false, true} {
			req := httptest.NewRequest("GET", path, nil)
			if auth {
				req.Header.Set("Authorization", "Bearer reader")
			}
			w := httptest.NewRecorder()
			s.Handler().ServeHTTP(w, req)
			if !auth {
				if w.Code != 401 {
					t.Fatal(w.Code)
				}
				continue
			}
			if w.Code != 200 {
				t.Fatal(w.Code, w.Body.String())
			}
			if strings.Contains(path, "summary") && (!strings.Contains(w.Body.String(), "<!doctype html>") || !strings.Contains(w.Header().Get("Content-Type"), "text/html") || w.Header().Get("Content-Security-Policy") == "") {
				t.Fatal("unsafe HTML response")
			}
			if strings.Contains(path, "digest") && !strings.Contains(w.Body.String(), `"enabled":false`) {
				t.Fatal(w.Body.String())
			}
		}
	}
}
