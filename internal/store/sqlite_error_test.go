package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	sqlite3 "modernc.org/sqlite/lib"
	"project-sentinel/internal/core"
)

type mockSQLError struct {
	code int
	msg  string
}

func (e mockSQLError) Error() string {
	return e.msg
}

func (e mockSQLError) Code() int {
	return e.code
}

func TestStorageErrorDetection(t *testing.T) {
	tests := []struct {
		name              string
		err               error
		expectedFull      bool
		expectedReadOnly  bool
		expectedExhausted bool
	}{
		{
			name:              "nil error",
			err:               nil,
			expectedFull:      false,
			expectedReadOnly:  false,
			expectedExhausted: false,
		},
		{
			name:              "mockSQLError SQLITE_FULL",
			err:               mockSQLError{code: sqlite3.SQLITE_FULL, msg: "disk full"},
			expectedFull:      true,
			expectedReadOnly:  false,
			expectedExhausted: true,
		},
		{
			name:              "wrapped mockSQLError SQLITE_FULL",
			err:               fmt.Errorf("execute batch insert: %w", mockSQLError{code: sqlite3.SQLITE_FULL, msg: "error"}),
			expectedFull:      true,
			expectedReadOnly:  false,
			expectedExhausted: true,
		},
		{
			name:              "mockSQLError SQLITE_READONLY",
			err:               mockSQLError{code: sqlite3.SQLITE_READONLY, msg: "attempt to write readonly"},
			expectedFull:      false,
			expectedReadOnly:  true,
			expectedExhausted: true,
		},
		{
			name:              "error message string disk is full",
			err:               errors.New("database or disk is full"),
			expectedFull:      true,
			expectedReadOnly:  false,
			expectedExhausted: true,
		},
		{
			name:              "error message string readonly",
			err:               errors.New("attempt to write a readonly database"),
			expectedFull:      false,
			expectedReadOnly:  true,
			expectedExhausted: true,
		},
		{
			name:              "unrelated error",
			err:               errors.New("syntax error at or near select"),
			expectedFull:      false,
			expectedReadOnly:  false,
			expectedExhausted: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsSQLiteFull(tc.err); got != tc.expectedFull {
				t.Errorf("IsSQLiteFull(%v) = %v, want %v", tc.err, got, tc.expectedFull)
			}
			if got := IsSQLiteReadOnly(tc.err); got != tc.expectedReadOnly {
				t.Errorf("IsSQLiteReadOnly(%v) = %v, want %v", tc.err, got, tc.expectedReadOnly)
			}
			if got := IsStorageExhausted(tc.err); got != tc.expectedExhausted {
				t.Errorf("IsStorageExhausted(%v) = %v, want %v", tc.err, got, tc.expectedExhausted)
			}
		})
	}
}

func TestSQLiteObservationStore_ReadOnlyExhaustionDetection(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")

	// 1. Create a valid database with schema
	rwStore, err := OpenSQLiteObservationStore(ctx, dbPath)
	if err != nil {
		t.Fatalf("failed to create rw store: %v", err)
	}

	obs := core.Observation{
		DeviceID:    "device-1",
		Destination: "1.1.1.1",
		Protocol:    "https",
		Bytes:       100,
		Connections: 1,
		ObservedAt:  time.Now().UTC(),
	}
	if err := rwStore.SaveObservations(ctx, []core.Observation{obs}); err != nil {
		t.Fatalf("initial write failed: %v", err)
	}
	_ = rwStore.Close()

	// 2. Open with read-only SQLite URI query parameter or chmod
	roURI := fmt.Sprintf("file:%s?mode=ro", filepath.ToSlash(dbPath))
	roStore, err := OpenSQLiteObservationStore(ctx, roURI)
	if err != nil {
		_ = os.Chmod(dbPath, 0444)
		roStore, err = OpenSQLiteObservationStore(ctx, dbPath)
		if err != nil {
			t.Skipf("cannot open read-only sqlite on this platform: %v", err)
		}
	}
	defer roStore.Close()

	if roStore.IsDiskExhausted() {
		t.Fatal("expected IsDiskExhausted initially false")
	}

	// 3. Attempt to save new observations to read-only DB
	err = roStore.SaveObservations(ctx, []core.Observation{obs})
	if err == nil {
		t.Fatal("expected write to read-only database to fail, but succeeded")
	}

	// Verify IsStorageExhausted detects the write failure
	if !IsStorageExhausted(err) {
		t.Fatalf("expected write error to be recognized as storage exhausted, got: %v", err)
	}

	// Verify store tracked disk exhaustion
	if !roStore.IsDiskExhausted() {
		t.Fatal("expected roStore.IsDiskExhausted() to be true after failure")
	}

	// Verify StorageDiagnostics reflects exhaustion
	diag, diagErr := roStore.StorageDiagnostics(ctx)
	if diagErr != nil {
		t.Fatalf("StorageDiagnostics failed: %v", diagErr)
	}
	if !diag.DiskExhausted {
		t.Fatal("expected diag.DiskExhausted to be true")
	}
	if diag.Warning == "" {
		t.Fatal("expected diag.Warning to be populated")
	}
}
