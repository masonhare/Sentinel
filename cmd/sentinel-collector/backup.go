package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

type backupFile struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}
type backupManifest struct {
	Version int          `json:"version"`
	Mode    string       `json:"mode"`
	Created string       `json:"created"`
	Files   []backupFile `json:"files"`
}

var backupNames = map[string]bool{"collector.db": true, "collector.db-wal": true, "collector.db-journal": true}

const backupLimit int64 = 8 << 30

func exportLocalBackup(database, path, mode string) error {
	if mode != "live" && mode != "demo" {
		return errors.New("invalid backup mode")
	}
	manifest := backupManifest{Version: 1, Mode: mode, Created: time.Now().UTC().Format(time.RFC3339)}
	for _, suffix := range []string{"", "-wal", "-journal"} {
		name := database + suffix
		info, err := os.Lstat(name)
		if os.IsNotExist(err) && suffix != "" {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() > backupLimit {
			return errors.New("unsupported or oversized local database")
		}
		f, err := os.Open(name)
		if err != nil {
			return err
		}
		h := sha256.New()
		_, err = io.Copy(h, f)
		closeErr := f.Close()
		if err != nil || closeErr != nil {
			return errors.Join(err, closeErr)
		}
		manifest.Files = append(manifest.Files, backupFile{"collector.db" + suffix, info.Size(), hex.EncodeToString(h.Sum(nil))})
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".sentinel-backup-*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	gz := gzip.NewWriter(temp)
	archive := tar.NewWriter(gz)
	raw, _ := json.Marshal(manifest)
	err = archive.WriteHeader(&tar.Header{Name: "manifest.json", Mode: 0600, Size: int64(len(raw)), Typeflag: tar.TypeReg})
	if err == nil {
		_, err = archive.Write(raw)
	}
	for _, entry := range manifest.Files {
		if err != nil {
			break
		}
		err = archive.WriteHeader(&tar.Header{Name: entry.Name, Mode: 0600, Size: entry.Size, Typeflag: tar.TypeReg})
		if err != nil {
			break
		}
		source, openErr := os.Open(database + entry.Name[len("collector.db"):])
		if openErr != nil {
			err = openErr
			break
		}
		_, err = io.CopyN(archive, source, entry.Size)
		err = errors.Join(err, source.Close())
	}
	err = errors.Join(err, archive.Close(), gz.Close(), temp.Close())
	if err != nil {
		return err
	}
	return os.Rename(tempPath, path)
}

// Only a fixed set of SQLite files is accepted; paths, symlinks, credentials and
// unbounded extraction are rejected. Every byte is checked before replacing data.
func readLocalBackup(path, staging string) (backupManifest, error) {
	var manifest backupManifest
	file, err := os.Open(path)
	if err != nil {
		return manifest, err
	}
	defer file.Close()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return manifest, errors.New("not a Sentinel backup")
	}
	defer gz.Close()
	archive := tar.NewReader(gz)
	head, err := archive.Next()
	if err != nil || head.Name != "manifest.json" || head.Size > 65536 || head.Typeflag != tar.TypeReg {
		return manifest, errors.New("invalid backup manifest")
	}
	raw, err := io.ReadAll(io.LimitReader(archive, 65537))
	if err != nil {
		return manifest, err
	}
	if json.Unmarshal(raw, &manifest) != nil || manifest.Version != 1 || (manifest.Mode != "live" && manifest.Mode != "demo") || len(manifest.Files) < 1 || len(manifest.Files) > 3 {
		return manifest, errors.New("unsupported Sentinel backup")
	}
	expected := map[string]backupFile{}
	var total int64
	for _, entry := range manifest.Files {
		total += entry.Size
		if !backupNames[entry.Name] || entry.Size < 0 || total > backupLimit || len(entry.SHA256) != 64 {
			return manifest, errors.New("invalid backup file")
		}
		if _, duplicate := expected[entry.Name]; duplicate {
			return manifest, errors.New("duplicate backup file")
		}
		expected[entry.Name] = entry
	}
	if _, ok := expected["collector.db"]; !ok {
		return manifest, errors.New("backup is missing network data")
	}
	seen := map[string]bool{}
	for {
		head, err = archive.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return manifest, err
		}
		entry, ok := expected[head.Name]
		if !ok || seen[head.Name] || head.Typeflag != tar.TypeReg || head.Size != entry.Size {
			return manifest, errors.New("unexpected backup content")
		}
		seen[head.Name] = true
		hash := sha256.New()
		var target io.Writer = hash
		var out *os.File
		if staging != "" {
			out, err = os.OpenFile(filepath.Join(staging, entry.Name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				return manifest, err
			}
			target = io.MultiWriter(hash, out)
		}
		_, err = io.CopyN(target, archive, entry.Size)
		if out != nil {
			err = errors.Join(err, out.Close())
		}
		if err != nil {
			return manifest, err
		}
		if hex.EncodeToString(hash.Sum(nil)) != entry.SHA256 {
			return manifest, errors.New("backup integrity check failed")
		}
	}
	if len(seen) != len(expected) {
		return manifest, errors.New("incomplete backup")
	}
	if staging != "" {
		f, err := os.Open(filepath.Join(staging, "collector.db"))
		if err != nil {
			return manifest, err
		}
		var header [16]byte
		_, err = io.ReadFull(f, header[:])
		f.Close()
		if err != nil || string(header[:]) != "SQLite format 3\x00" {
			return manifest, errors.New("backup contains invalid network data")
		}
	}
	return manifest, nil
}

func importLocalBackup(database, path string) (backupManifest, error) {
	var manifest backupManifest
	directory := filepath.Dir(database)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return manifest, err
	}
	staging, err := os.MkdirTemp(directory, ".restore-")
	if err != nil {
		return manifest, err
	}
	// Staging remains local on failure for inspection; no existing data is touched
	// until archive structure and checksums have all passed.
	manifest, err = readLocalBackup(path, staging)
	if err != nil {
		return manifest, err
	}
	recovery, err := os.MkdirTemp(directory, "before-import-")
	if err != nil {
		return manifest, err
	}
	old := []string{}
	installed := []string{}
	rollback := func(cause error) error {
		for _, name := range installed {
			cause = errors.Join(cause, os.Rename(filepath.Join(directory, name), filepath.Join(staging, name)))
		}
		for _, name := range old {
			cause = errors.Join(cause, os.Rename(filepath.Join(recovery, name), database+name[len("collector.db"):]))
		}
		return cause
	}
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		source := database + suffix
		name := "collector.db" + suffix
		if _, err = os.Lstat(source); os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return manifest, rollback(err)
		}
		if err = os.Rename(source, filepath.Join(recovery, name)); err != nil {
			return manifest, rollback(err)
		}
		old = append(old, name)
	}
	for _, entry := range manifest.Files {
		if err = os.Rename(filepath.Join(staging, entry.Name), database+entry.Name[len("collector.db"):]); err != nil {
			return manifest, rollback(err)
		}
		installed = append(installed, entry.Name)
	}
	return manifest, nil
}

func backupCLI(database, exportPath, importPath, inspectPath, mode string) error {
	switch {
	case exportPath != "":
		if database == "" {
			return errors.New("database required")
		}
		return exportLocalBackup(database, exportPath, mode)
	case inspectPath != "":
		manifest, err := readLocalBackup(inspectPath, "")
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(manifest)
	case importPath != "":
		if database == "" {
			return errors.New("database required")
		}
		manifest, err := importLocalBackup(database, importPath)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(manifest)
	}
	return fmt.Errorf("choose a backup operation")
}
