package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/mattn/go-isatty"
)

// Terminal prints progress on stderr and keeps structured stdout unpolluted.
type Terminal struct {
	out                  io.Writer
	interactive, verbose bool
	mu                   sync.Mutex
	last                 time.Time
	err                  error
}

func terminalWriter(w io.Writer) bool {
	f, ok := w.(interface{ Fd() uintptr })
	return ok && (isatty.IsTerminal(f.Fd()) || isatty.IsCygwinTerminal(f.Fd()))
}

// NewTerminal enables styling only when both streams are terminals, JSON is off and NO_COLOR is unset.
func NewTerminal(stdout, stderr io.Writer, jsonOutput, verbose bool) *Terminal {
	return newTerminal(stdout, stderr, jsonOutput, verbose, terminalWriter, enableANSI)
}

func newTerminal(stdout, stderr io.Writer, jsonOutput, verbose bool, probe func(io.Writer) bool, ansi func(io.Writer) bool) *Terminal {
	_, noColor := os.LookupEnv("NO_COLOR")
	interactive := !jsonOutput && !noColor && os.Getenv("TERM") != "dumb" && probe(stdout) && probe(stderr)
	if interactive {
		interactive = ansi(stderr)
	}
	return &Terminal{out: stderr, interactive: interactive, verbose: verbose}
}

// Interactive reports whether animated terminal output is available.
func (t *Terminal) Interactive() bool { return t.interactive }

// Enabled reports whether diagnostic progress was requested or a terminal is available.
func (t *Terminal) Enabled() bool { return t.interactive || t.verbose }
func (t *Terminal) write(text string) {
	if t.err == nil {
		_, t.err = io.WriteString(t.out, text)
	}
}

// Header labels an interactive command invocation.
func (t *Terminal) Header(command string) {
	if !t.Enabled() {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.interactive {
		t.write("\x1b[1m" + command + "\x1b[0m\n")
	} else {
		t.write(command + "\n")
	}
}

// Status displays a severity label without changing report contents.
func (t *Terminal) Status(level, message string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	label := strings.ToUpper(level)
	if t.interactive {
		color := "36"
		switch level {
		case "success", "low":
			color = "32"
		case "warning", "medium":
			color = "33"
		case "error", "high", "critical":
			color = "31"
		}
		t.write("\x1b[" + color + "m[" + label + "]\x1b[0m " + message + "\n")
	} else {
		t.write("[" + label + "] " + message + "\n")
	}
}

// Detail emits extra operator context only when -verbose was selected.
func (t *Terminal) Detail(message string) {
	if !t.verbose {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.interactive {
		t.write("\x1b[2m" + message + "\x1b[0m\n")
	} else {
		t.write(message + "\n")
	}
}

// Progress displays actual counts after committed work; it never estimates completion by time.
func (t *Terminal) Progress(label string, done, total int64, finished bool) {
	if !t.Enabled() {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !finished && !t.last.IsZero() && time.Since(t.last) < 250*time.Millisecond {
		return
	}
	t.last = time.Now()
	if !t.interactive {
		t.write(fmt.Sprintf("%s: %d / %d\n", label, done, total))
		return
	}
	percent := int64(100)
	if total > 0 {
		percent = done * 100 / total
	}
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	filled := int(percent / 5)
	end := ""
	if finished {
		end = "\n"
	}
	t.write(fmt.Sprintf("\r\x1b[2K%s [%s%s] %3d%% (%d / %d)%s", label, strings.Repeat("=", filled), strings.Repeat(" ", 20-filled), percent, done, total, end))
}

// Live reports measured throughput and memory; updates are bounded to four per second.
func (t *Terminal) Live(label string, count uint64, elapsed time.Duration, heap uint64) {
	if !t.Enabled() {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.last.IsZero() && time.Since(t.last) < 250*time.Millisecond {
		return
	}
	t.last = time.Now()
	rate := float64(0)
	if elapsed > 0 {
		rate = float64(count) / elapsed.Seconds()
	}
	prefix, end := "", "\n"
	if t.interactive {
		prefix, end = "\r\x1b[2K", ""
	}
	t.write(fmt.Sprintf("%s%s: %d processed, %.0f records/s, %.1f MiB Go heap%s", prefix, label, count, rate, float64(heap)/(1024*1024), end))
}

// End clears a live line before final summaries.
func (t *Terminal) End() {
	if !t.interactive {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.write("\r\x1b[2K")
}

// Err reports any diagnostic write failure.
func (t *Terminal) Err() error { t.mu.Lock(); defer t.mu.Unlock(); return t.err }

// JSONLines converts concurrent textual service log writes into JSON-line events.
type JSONLines struct {
	mu      sync.Mutex
	out     io.Writer
	pending []byte
}

// NewJSONLines creates a writer that emits complete JSON log lines.
func NewJSONLines(out io.Writer) *JSONLines { return &JSONLines{out: out} }
func (w *JSONLines) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.pending = append(w.pending, p...)
	for {
		index := bytes.IndexByte(w.pending, '\n')
		if index < 0 {
			break
		}
		line := string(w.pending[:index])
		w.pending = w.pending[index+1:]
		if err := json.NewEncoder(w.out).Encode(map[string]string{"time": time.Now().UTC().Format(time.RFC3339Nano), "message": line}); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

// Flush writes a pending unterminated JSON log line.
func (w *JSONLines) Flush() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.pending) == 0 {
		return nil
	}
	err := json.NewEncoder(w.out).Encode(map[string]string{"time": time.Now().UTC().Format(time.RFC3339Nano), "message": string(w.pending)})
	w.pending = nil
	return err
}
