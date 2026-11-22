package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopDownload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Sentinel Setup.exe")
	os.WriteFile(path, []byte("fake installer"), 0600)
	handler := desktopDownloads(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("next handler")) }), path)
	for _, tc := range []struct {
		method, path string
		status       int
		contains     string
	}{{"GET", "/downloads/release.json", 200, `"available":true`}, {"GET", "/downloads/windows?path=private.key", 200, "fake installer"}, {"HEAD", "/downloads/windows", 200, ""}, {"POST", "/downloads/windows", 405, "Method not allowed"}, {"GET", "/api/portal", 200, "next handler"}} {
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest(tc.method, tc.path, nil))
		if res.Code != tc.status || !strings.Contains(res.Body.String(), tc.contains) {
			t.Fatalf("%s %s: %d %s", tc.method, tc.path, res.Code, res.Body.String())
		}
	}
}
func TestDesktopDownloadMissingOrPrivate(t *testing.T) {
	for _, name := range []string{"missing.exe", "secret.key"} {
		path := filepath.Join(t.TempDir(), name)
		if name == "secret.key" {
			os.WriteFile(path, []byte("private"), 0600)
		}
		handler := desktopDownloads(http.NotFoundHandler(), path)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest("GET", "/downloads/windows", nil))
		if res.Code != 404 || strings.Contains(res.Body.String(), "private") {
			t.Fatal("published an unexpected file")
		}
	}
}
