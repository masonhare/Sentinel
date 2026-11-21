// Package cleanup reports secondary resource-release failures without replacing
// the primary operation's result. Never use it to ignore persistence failures.
package cleanup

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log"
	"net"
	"os"
)

// Report records a secondary cleanup failure; expected already-closed/cancelled
// outcomes do not indicate another operation needs to be retried.
func Report(err error) {
	if err == nil || errors.Is(err, sql.ErrTxDone) || errors.Is(err, net.ErrClosed) || errors.Is(err, context.Canceled) {
		return
	}
	log.Printf("Sentinel resource cleanup failed: %v", err)
}

// Close releases a resource at a return/defer boundary and reports any failure.
func Close(resource io.Closer) { Report(resource.Close()) }

// Rollback releases a transaction; a successful prior commit is not an error.
func Rollback(tx *sql.Tx) { Report(tx.Rollback()) }

// Remove releases a temporary/owned file and tolerates prior successful removal.
func Remove(path string) {
	err := os.Remove(path)
	if !errors.Is(err, os.ErrNotExist) {
		Report(err)
	}
}
