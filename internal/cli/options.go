// Package cli provides common command-line parsing, diagnostics and output conventions.
package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
)

// Version may be supplied at build time with -ldflags '-X project-sentinel/internal/cli.Version=...'.
var Version = "development"

// UsageError distinguishes invalid arguments/configuration from an operational failure.
type UsageError struct{ Err error }

func (e *UsageError) Error() string { return e.Err.Error() }
func (e *UsageError) Unwrap() error { return e.Err }

// Invalid reports an argument/configuration failure using exit code 2.
func Invalid(err error) error {
	if err == nil {
		return nil
	}
	return &UsageError{err}
}

// ExitCode is 0 for success/help, 2 for configuration errors and 1 for operational errors.
func ExitCode(err error) int {
	if err == nil || errors.Is(err, flag.ErrHelp) {
		return 0
	}
	var usage *UsageError
	if errors.As(err, &usage) {
		return 2
	}
	return 1
}

// Options contains the common flags. Database is only consumed by database commands.
type Options struct {
	Config, Database             string
	JSON, Verbose, Version, Help bool
}

// Register installs common flags and keeps the old -database spelling as an alias.
func Register(f *flag.FlagSet) *Options {
	o := &Options{}
	f.StringVar(&o.Config, "config", "", "JSON object of this command's flag defaults; explicit CLI flags win")
	if existing := f.Lookup("database"); existing != nil {
		f.Var(existing.Value, "db", "alias for -database")
	} else {
		f.StringVar(&o.Database, "db", "", "SQLite path for database commands; other commands explain their supported input")
	}
	if f.Lookup("json") == nil {
		f.BoolVar(&o.JSON, "json", false, "machine-readable JSON output; server logs use one JSON object per line")
	}
	f.BoolVar(&o.Verbose, "verbose", false, "include operator diagnostics on stderr")
	f.BoolVar(&o.Version, "version", false, "print command version and exit")
	f.BoolVar(&o.Help, "help", false, "show usage and exit")
	f.BoolVar(&o.Help, "h", false, "alias for -help")
	return o
}

// Parse applies CLI flags first, then file defaults only for flags not explicitly set.
// This preserves precedence without a second argument parser or changing process environment.
func Parse(f *flag.FlagSet, args []string, o *Options, out io.Writer) error {
	if err := f.Parse(args); err != nil {
		return Invalid(err)
	}
	if o.Help {
		f.Usage()
		return flag.ErrHelp
	}
	if o.Version {
		revision := ""
		if info, ok := debug.ReadBuildInfo(); ok {
			for _, item := range info.Settings {
				if item.Key == "vcs.revision" {
					revision = item.Value
					if len(revision) > 12 {
						revision = revision[:12]
					}
				}
			}
		}
		if revision == "" {
			revision = "unversioned"
		}
		if v := f.Lookup("json"); v != nil && v.Value.String() == "true" {
			err := json.NewEncoder(out).Encode(map[string]string{"command": f.Name(), "version": Version, "go": runtime.Version(), "revision": revision})
			if err != nil {
				return err
			}
			return flag.ErrHelp
		}
		_, err := fmt.Fprintf(out, "%s %s (%s; %s)\n", f.Name(), Version, runtime.Version(), revision)
		if err != nil {
			return err
		}
		return flag.ErrHelp
	}
	if f.NArg() != 0 {
		return Invalid(errors.New("unexpected positional arguments; use -help for options"))
	}
	if o.Config != "" {
		file, err := os.Open(o.Config)
		if err != nil {
			return Invalid(fmt.Errorf("read -config: %w", err))
		}
		data, readErr := io.ReadAll(io.LimitReader(file, 65537))
		closeErr := file.Close()
		if err = errors.Join(readErr, closeErr); err != nil {
			return Invalid(err)
		}
		if len(data) > 65536 {
			return Invalid(errors.New("config exceeds 64 KiB"))
		}
		var values map[string]json.RawMessage
		dec := json.NewDecoder(bytes.NewReader(data))
		if err = dec.Decode(&values); err != nil || values == nil {
			return Invalid(errors.New("config must be a JSON object of command flag names"))
		}
		if dec.Decode(new(any)) != io.EOF {
			return Invalid(errors.New("config must contain one JSON object"))
		}
		visited := map[string]bool{}
		f.Visit(func(v *flag.Flag) { visited[v.Name] = true })
		if visited["db"] || visited["database"] {
			visited["db"], visited["database"] = true, true
		}
		keys := []string{}
		for key := range values {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		if a, ok := values["db"]; ok {
			if b, other := values["database"]; other && !bytes.Equal(a, b) {
				return Invalid(errors.New("config contains conflicting db/database aliases"))
			}
		}
		for _, key := range keys {
			v := f.Lookup(key)
			if v == nil || key == "config" || key == "version" || key == "help" || key == "h" {
				return Invalid(fmt.Errorf("unsupported config option %q", key))
			}
			var raw any
			decoder := json.NewDecoder(bytes.NewReader(values[key]))
			decoder.UseNumber()
			if err = decoder.Decode(&raw); err != nil {
				return Invalid(err)
			}
			var value string
			switch item := raw.(type) {
			case string:
				value = item
			case bool:
				value = strconv.FormatBool(item)
			case json.Number:
				value = item.String()
			default:
				return Invalid(fmt.Errorf("config option %q requires a string, number or boolean", key))
			}
			if !visited[key] {
				if err = f.Set(key, value); err != nil {
					return Invalid(fmt.Errorf("config option %q: %w", key, err))
				}
			}
		}
	}
	if v := f.Lookup("json"); v != nil {
		value, err := strconv.ParseBool(v.Value.String())
		if err != nil {
			return Invalid(err)
		}
		o.JSON = value
	}
	return nil
}

// CreateArtifact writes a new report file and propagates write/close errors.
func CreateArtifact(path string, write func(io.Writer) error) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return Invalid(fmt.Errorf("output exists; choose a new filename: %w", err))
		}
		return err
	}
	return errors.Join(write(file), file.Close())
}

// ExistingFile validates explicit input paths without creating or changing files.
func ExistingFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return Invalid(fmt.Errorf("read input file %q: %w", path, err))
	}
	if !info.Mode().IsRegular() {
		return Invalid(fmt.Errorf("input %q must be a regular file", path))
	}
	f, err := os.Open(path)
	if err != nil {
		return Invalid(fmt.Errorf("read input file %q: %w", path, err))
	}
	return Invalid(f.Close())
}

// NoDatabase rejects a recognized common flag where using a database would change the workload.
func NoDatabase(o *Options, alternative string) error {
	if o.Database != "" {
		return Invalid(fmt.Errorf("-db is not used by this command; %s", alternative))
	}
	return nil
}

// Finish writes one consistent diagnostic and returns the process exit code.
func Finish(err error, out, stderr io.Writer) int {
	code := ExitCode(err)
	if code == 0 {
		return 0
	}
	terminal := NewTerminal(out, stderr, false, false)
	terminal.Status("error", err.Error())
	return code
}
