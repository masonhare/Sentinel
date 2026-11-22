package demo

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"sync/atomic"
	"time"
)

// Receiver confines demonstration webhook delivery to this process's loopback
// listener. Real HTTP requests, response codes and latency feed the real dispatcher.
type Receiver struct {
	server   *http.Server
	listener net.Listener
	requests atomic.Uint64
}

// NewReceiver starts the simulation's isolated local notification receiver.
func NewReceiver() (*Receiver, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	r := &Receiver{listener: listener}
	r.server = &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.Method != "POST" {
			w.WriteHeader(405)
			return
		}
		data, err := io.ReadAll(http.MaxBytesReader(w, q.Body, 1<<20))
		if err != nil || !json.Valid(data) {
			w.WriteHeader(400)
			return
		}
		n := r.requests.Add(1)
		select {
		case <-q.Context().Done():
			return
		case <-time.After(5 * time.Millisecond):
		}
		if n%5 == 0 {
			w.WriteHeader(503)
			return
		}
		w.WriteHeader(204)
	})}
	go func() { _ = r.server.Serve(listener) }()
	return r, nil
}

// URL returns the simulation receiver's local endpoint.
func (r *Receiver) URL() string {
	return "http://" + r.listener.Addr().String() + "/simulation-webhook"
}

// Close releases the receiver's owned resources.
func (r *Receiver) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	return r.server.Shutdown(ctx)
}
