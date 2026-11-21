package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestBuiltCommandsHaveConsistentHelpVersionAndExitCodes(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the five command executables")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.db")
	invalid := filepath.Join(dir, "invalid-input")
	if err = os.WriteFile(invalid, []byte("not a valid SQLite or PCAP file"), 0600); err != nil {
		t.Fatal(err)
	}
	commands := []struct {
		name             string
		bad, operational []string
	}{
		{"sentinel", []string{"--port", "not-a-port"}, []string{"--collector", "pcap", "--pcap", invalid}},
		{"sentinel-prune", []string{"--db", missing}, []string{"--db", invalid, "--apply"}},
		{"report-summary", []string{"--format", "unsupported"}, []string{"--url", "http://127.0.0.1:1", "--timeout", "100ms"}},
		{"benchmark-stream", []string{"--rates", "invalid"}, []string{"--quick", "--mode", "buffer", "--burst", "100", "--out-json", filepath.Join(dir, "absent", "report.json")}},
		{"evaluate-benchmark", []string{"--baseline-days", "0"}, []string{"--baseline-days", "1", "--eval-days", "1", "--out", filepath.Join(dir, "absent", "evaluation.json")}},
	}
	for _, item := range commands {
		t.Run(item.name, func(t *testing.T) {
			binary := filepath.Join(dir, item.name)
			if runtime.GOOS == "windows" {
				binary += ".exe"
			}
			build := exec.Command("go", "build", "-o", binary, "./cmd/"+item.name)
			build.Dir = root
			if output, err := build.CombinedOutput(); err != nil {
				t.Fatalf("build %s: %v %s", item.name, err, output)
			}
			invoke := func(args []string) (int, string, string) {
				t.Helper()
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				command := exec.CommandContext(ctx, binary, args...)
				command.Dir = dir
				command.Env = append(os.Environ(), "NO_COLOR=1", "SENTINEL_DB_PATH=", "SENTINEL_DATABASE_PATH=", "SENTINEL_COLLECTOR_SOURCE=none", "SENTINEL_PCAP_PATH=", "SENTINEL_FLOW_PATH=", "SENTINEL_AUTH_ENABLED=false", "SENTINEL_ALERT_WEBHOOK_URL=", "SENTINEL_DIGEST_WEBHOOK_URL=")
				var out, diag bytes.Buffer
				command.Stdout = &out
				command.Stderr = &diag
				err := command.Run()
				if ctx.Err() != nil {
					t.Fatalf("command did not terminate: %v %v", args, ctx.Err())
				}
				code := 0
				if err != nil {
					if failure, ok := err.(*exec.ExitError); ok {
						code = failure.ExitCode()
					} else {
						t.Fatal(err)
					}
				}
				return code, out.String(), diag.String()
			}
			for _, flag := range []string{"-help", "--help"} {
				code, _, text := invoke([]string{flag})
				if code != 0 || !strings.Contains(text, "-version") || !strings.Contains(text, "-config") {
					t.Fatal(flag, code, text)
				}
			}
			code, out, diag := invoke([]string{"--version", "--json"})
			var version map[string]string
			if code != 0 || json.Unmarshal([]byte(out), &version) != nil || version["command"] != item.name || strings.Contains(diag, "\x1b") {
				t.Fatal(code, out, diag)
			}
			code, _, diag = invoke(item.bad)
			if code != 2 || strings.Contains(diag, "\x1b") {
				t.Fatal("invalid argument exit", code, diag)
			}
			code, _, diag = invoke(item.operational)
			if code != 1 || strings.Contains(diag, "\x1b") {
				t.Fatal("operational failure exit", code, diag)
			}
		})
	}
}
