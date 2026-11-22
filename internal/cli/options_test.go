package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigPrecedenceAliasesAndValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "options.json")
	if err := os.WriteFile(path, []byte(`{"db":"from-config.db","days":14,"json":true,"verbose":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	f := flag.NewFlagSet("test", flag.ContinueOnError)
	f.SetOutput(&output)
	database := f.String("database", "default.db", "")
	days := f.Int("days", 30, "")
	options := Register(f)
	if err := Parse(f, []string{"--config", path, "-database", "explicit.db", "--days=7"}, options, &output); err != nil {
		t.Fatal(err)
	}
	if *database != "explicit.db" || *days != 7 || !options.JSON || !options.Verbose {
		t.Fatal(*database, *days, *options)
	}
	if err := os.WriteFile(path, []byte(`{"typo":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	f = flag.NewFlagSet("test", flag.ContinueOnError)
	options = Register(f)
	if err := Parse(f, []string{"-config", path}, options, io.Discard); ExitCode(err) != 2 {
		t.Fatal("unknown configuration key accepted", err)
	}
	if err := os.WriteFile(path, []byte(`{"json":true} {}`), 0600); err != nil {
		t.Fatal(err)
	}
	f = flag.NewFlagSet("test", flag.ContinueOnError)
	options = Register(f)
	if err := Parse(f, []string{"-config", path}, options, io.Discard); ExitCode(err) != 2 {
		t.Fatal("multiple config objects accepted", err)
	}
}

func TestHelpVersionAndExitClassification(t *testing.T) {
	for _, args := range [][]string{{"-help"}, {"--help"}, {"-h"}, {"--version"}, {"--version", "--json"}} {
		var out, diag bytes.Buffer
		f := flag.NewFlagSet("example", flag.ContinueOnError)
		f.SetOutput(&diag)
		o := Register(f)
		err := Parse(f, args, o, &out)
		if ExitCode(err) != 0 {
			t.Fatal(args, err)
		}
		if args[len(args)-1] == "--json" {
			var v map[string]string
			if json.Unmarshal(out.Bytes(), &v) != nil || v["command"] != "example" {
				t.Fatal(out.String())
			}
		}
	}
	if ExitCode(errors.New("disk full")) != 1 || ExitCode(Invalid(errors.New("bad flag"))) != 2 || ExitCode(context.Canceled) != 1 {
		t.Fatal("exit code categories changed")
	}
	var out, diag bytes.Buffer
	f := flag.NewFlagSet("example", flag.ContinueOnError)
	f.SetOutput(&diag)
	o := Register(f)
	if err := Parse(f, []string{"--no-such-option"}, o, &out); ExitCode(err) != 2 {
		t.Fatal(err)
	}
}

func TestArtifactsDoNotOverwriteAndKeepWriteErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.json")
	if err := CreateArtifact(path, func(w io.Writer) error { _, err := io.WriteString(w, "original"); return err }); err != nil {
		t.Fatal(err)
	}
	if err := CreateArtifact(path, func(w io.Writer) error { _, err := io.WriteString(w, "replacement"); return err }); ExitCode(err) != 2 {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "original" {
		t.Fatal(string(data), err)
	}
	want := errors.New("write failed")
	err = CreateArtifact(filepath.Join(t.TempDir(), "broken.json"), func(io.Writer) error { return want })
	if !errors.Is(err, want) {
		t.Fatal(err)
	}
	if err = ExistingFile(filepath.Join(t.TempDir(), "missing")); ExitCode(err) != 2 || !strings.Contains(err.Error(), "input") {
		t.Fatal(err)
	}
}
