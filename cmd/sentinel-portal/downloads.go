package main

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed release.json
var desktopReleaseNotes []byte

// The public download URL serves only the operator-selected installer, never a
// request-supplied file path or the private runtime directory.
func desktopDownloads(next http.Handler, installer string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/downloads/windows" && r.URL.Path != "/downloads/release.json" {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Method not allowed", 405)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		file, err := os.Open(installer)
		if err == nil {
			defer file.Close()
		}
		var size int64
		var available bool
		if err == nil {
			if info, e := file.Stat(); e == nil && info.Mode().IsRegular() && strings.EqualFold(filepath.Ext(installer), ".exe") {
				available = true
				size = info.Size()
			}
		}
		if r.URL.Path == "/downloads/release.json" {
			w.Header().Set("Content-Type", "application/json")
			if r.Method != "HEAD" {
				var metadata map[string]any
				if err := json.Unmarshal(desktopReleaseNotes, &metadata); err != nil {
					http.Error(w, "Release information unavailable", 503)
					return
				}
				metadata["available"] = available
				metadata["platform"] = "Windows"
				metadata["architecture"] = "x64"
				metadata["size"] = size
				_ = json.NewEncoder(w).Encode(metadata)
			}
			return
		}
		if !available {
			http.Error(w, "The Windows installer has not been published on this server yet.", 404)
			return
		}
		info, _ := file.Stat()
		_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="Sentinel-Setup.exe"`)
		http.ServeContent(w, r, "Sentinel-Setup.exe", info.ModTime(), file)
	})
}
