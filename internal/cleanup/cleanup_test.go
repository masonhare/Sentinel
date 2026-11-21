package cleanup

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log"
	"net"
	"testing"
)

type failingCloser struct{ calls int }

func (c *failingCloser) Close() error { c.calls++; return errors.New("secondary close failure") }

func TestCleanupReportsFailureAndToleratesCompletedResources(t *testing.T) {
	var out bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&out)
	defer log.SetOutput(previous)
	for _, err := range []error{nil, context.Canceled, sql.ErrTxDone, net.ErrClosed} {
		Report(err)
	}
	if out.Len() != 0 {
		t.Fatal("normal completed resources produced an error")
	}
	c := &failingCloser{}
	Close(c)
	if c.calls != 1 || !bytes.Contains(out.Bytes(), []byte("secondary close failure")) {
		t.Fatal("close failure was lost", c.calls, out.String())
	}
}
