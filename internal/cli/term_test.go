package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func withoutNoColor(t *testing.T) {
	t.Helper()
	old, exists := os.LookupEnv("NO_COLOR")
	if err := os.Unsetenv("NO_COLOR"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if exists {
			_ = os.Setenv("NO_COLOR", old)
		} else {
			_ = os.Unsetenv("NO_COLOR")
		}
	})
	t.Setenv("TERM", "xterm")
}
func TestTerminalStylingProgressAndSuppression(t *testing.T) {
	withoutNoColor(t)
	for _, mode := range []string{"tty", "piped", "json", "no-color"} {
		t.Run(mode, func(t *testing.T) {
			var out, diag bytes.Buffer
			if mode == "no-color" {
				t.Setenv("NO_COLOR", "1")
			}
			terminal := newTerminal(&out, &diag, mode == "json", true, func(io.Writer) bool { return mode != "piped" }, func(io.Writer) bool { return true })
			terminal.Header("Test")
			terminal.Status("high", "Finding")
			terminal.Detail("Diagnostics")
			terminal.Progress("Deleted", 2, 4, true)
			terminal.Live("buffer", 100, time.Second, 1024)
			terminal.End()
			hasANSI := strings.Contains(diag.String(), "\x1b[")
			if hasANSI != (mode == "tty") {
				t.Fatal(mode, diag.String())
			}
			if out.Len() != 0 {
				t.Fatal("diagnostics polluted stdout")
			}
			if !strings.Contains(diag.String(), "2 / 4") {
				t.Fatal("actual progress missing")
			}
		})
	}
}

func TestJSONLinesHandlesPartialAndConcurrentWrites(t *testing.T) {
	var out bytes.Buffer
	writer := NewJSONLines(&out)
	if _, err := writer.Write([]byte("partial")); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Fatal("partial JSON emitted")
	}
	if _, err := writer.Write([]byte(" line\n")); err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	for i := 0; i < 10; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			if _, err := writer.Write([]byte("event\n")); err != nil {
				t.Error(err)
			}
		}()
	}
	workers.Wait()
	if _, err := writer.Write([]byte("tail")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Flush(); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 12 {
		t.Fatal(len(lines))
	}
	for _, line := range lines {
		var value map[string]string
		if err := json.Unmarshal([]byte(line), &value); err != nil || value["time"] == "" || value["message"] == "" {
			t.Fatal(line, err)
		}
	}
}
