package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCLI(t *testing.T) {
	path := filepath.Join(t.TempDir(), "demo.db")
	if err := run([]string{"-database", path, "-at", "2026-11-10T12:30:00Z"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	if run([]string{"-database", path}) == nil {
		t.Fatal("overwrite accepted")
	}
	if run([]string{"-at", "bad"}) == nil {
		t.Fatal("bad date accepted")
	}
	if run([]string{"-unknown"}) == nil {
		t.Fatal("bad flag accepted")
	}
}
