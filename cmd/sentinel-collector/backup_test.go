package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestBackupRoundTripAndRecovery(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source.db")
	data := append([]byte("SQLite format 3\x00"), bytes.Repeat([]byte{42}, 4096)...)
	if err := os.WriteFile(source, data, 0600); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(source+"-wal", []byte("saved wal"), 0600)
	archive := filepath.Join(dir, "history.sentinelbackup")
	if err := exportLocalBackup(source, archive, "demo"); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(dir, "guest", "collector.db")
	os.MkdirAll(filepath.Dir(destination), 0700)
	os.WriteFile(destination, []byte("previous data"), 0600)
	manifest, err := importLocalBackup(destination, archive)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Mode != "demo" {
		t.Fatal("lost mode")
	}
	got, _ := os.ReadFile(destination)
	if !bytes.Equal(got, data) {
		t.Fatal("database did not roundtrip")
	}
	wal, _ := os.ReadFile(destination + "-wal")
	if string(wal) != "saved wal" {
		t.Fatal("lost WAL")
	}
	old, _ := filepath.Glob(filepath.Join(filepath.Dir(destination), "before-import-*", "collector.db"))
	if len(old) != 1 {
		t.Fatal("missing recovery copy")
	}
	saved, _ := os.ReadFile(old[0])
	if string(saved) != "previous data" {
		t.Fatal("recovery changed")
	}
}

func TestBackupRejectsTamperingAndUnexpectedPaths(t *testing.T) {
	for _, maliciousPath := range []bool{false, true} {
		t.Run(map[bool]string{false: "checksum", true: "path"}[maliciousPath], func(t *testing.T) {
			dir := t.TempDir()
			source := filepath.Join(dir, "source.db")
			os.WriteFile(source, append([]byte("SQLite format 3\x00"), bytes.Repeat([]byte{1}, 100)...), 0600)
			original := filepath.Join(dir, "original")
			if err := exportLocalBackup(source, original, "live"); err != nil {
				t.Fatal(err)
			}
			input, _ := os.Open(original)
			defer input.Close()
			reader, _ := gzip.NewReader(input)
			defer reader.Close()
			tr := tar.NewReader(reader)
			changed, _ := os.Create(filepath.Join(dir, "bad"))
			gz := gzip.NewWriter(changed)
			tw := tar.NewWriter(gz)
			for {
				head, err := tr.Next()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				data, _ := io.ReadAll(tr)
				if head.Name == "collector.db" {
					if maliciousPath {
						head.Name = "../outside.db"
					} else {
						data[len(data)-1] ^= 1
					}
				}
				tw.WriteHeader(head)
				tw.Write(data)
			}
			tw.Close()
			gz.Close()
			changed.Close()
			destination := filepath.Join(dir, "collector.db")
			os.WriteFile(destination, []byte("keep me"), 0600)
			if _, err := importLocalBackup(destination, filepath.Join(dir, "bad")); err == nil {
				t.Fatal("accepted unsafe backup")
			}
			got, _ := os.ReadFile(destination)
			if string(got) != "keep me" {
				t.Fatal("failed import changed data")
			}
			if _, err := os.Stat(filepath.Join(dir, "outside.db")); !os.IsNotExist(err) {
				t.Fatal("extracted outside destination")
			}
		})
	}
}
