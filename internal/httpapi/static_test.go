package httpapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestServer_RegisterStatic(t *testing.T) {
	tempDir := t.TempDir()

	indexContent := "<html><body><h1>Sentinel SPA</h1></body></html>"
	if err := os.WriteFile(filepath.Join(tempDir, "index.html"), []byte(indexContent), 0644); err != nil {
		t.Fatal(err)
	}

	jsContent := "console.log('sentinel assets');"
	if err := os.WriteFile(filepath.Join(tempDir, "app.js"), []byte(jsContent), 0644); err != nil {
		t.Fatal(err)
	}

	server, err := New(8080, time.Second, []string{"http://localhost:5173"})
	if err != nil {
		t.Fatal(err)
	}
	server.RegisterStatic(tempDir)

	// API route to ensure /api routes take precedence
	server.Router.HandleFunc("GET /api/test", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok"}`))
	})

	handler := server.Handler()

	t.Run("serves root index.html", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "Sentinel SPA") {
			t.Fatalf("unexpected body: %s", rec.Body.String())
		}
	})

	t.Run("serves static file directly", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/app.js", nil)
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "sentinel assets") {
			t.Fatalf("unexpected body: %s", rec.Body.String())
		}
	})

	t.Run("spa client route fallback to index.html", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/devices", nil)
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "Sentinel SPA") {
			t.Fatalf("unexpected body: %s", rec.Body.String())
		}
	})

	t.Run("api routes are preserved", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/test", nil)
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), `"status":"ok"`) {
			t.Fatalf("unexpected body: %s", rec.Body.String())
		}
	})

	t.Run("unmatched api routes return 404 JSON", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/nonexistent", nil)
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", rec.Code)
		}
		body, _ := io.ReadAll(rec.Body)
		if !strings.Contains(string(body), `{"error":"not found"}`) {
			t.Fatalf("expected json error, got: %s", string(body))
		}
	})

	t.Run("directory traversal prevented", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/../../../etc/passwd", nil)
		handler.ServeHTTP(rec, req)

		// Either forbidden, 404, or fallback to index.html within sandbox
		if strings.Contains(rec.Body.String(), "root:") {
			t.Fatal("directory traversal succeeded")
		}
	})
}

func TestStaticModuleSameOrigin(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "app.js"), []byte("document.body.textContent='Loaded';"), 0600); err != nil {
		t.Fatal(err)
	}
	server, err := New(8080, time.Second, []string{"http://localhost:5173"})
	if err != nil {
		t.Fatal(err)
	}
	server.RegisterStatic(dir)
	for _, tc := range []struct {
		origin string
		status int
	}{{"http://127.0.0.1:8080", 200}, {"http://127.0.0.1:8081", 403}, {"https://127.0.0.1:8080", 403}, {"http://evil.example", 403}, {"http://localhost:5173", 200}} {
		req := httptest.NewRequest("GET", "http://127.0.0.1:8080/app.js", nil)
		req.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		server.Handler().ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Fatalf("origin %s: got %d", tc.origin, w.Code)
		}
		if w.Code == 200 && (!strings.Contains(w.Header().Get("Content-Type"), "javascript") || !strings.Contains(w.Body.String(), "Loaded")) {
			t.Fatal("module not served as JavaScript")
		}
	}
}
