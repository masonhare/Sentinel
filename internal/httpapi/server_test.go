package httpapi

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRoutingAndCORS(t *testing.T) {
	s, err := New(8080, time.Second, []string{"http://localhost:5173"})
	if err != nil {
		t.Fatal(err)
	}
	s.Router.HandleFunc("GET /example", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	for _, tc := range []struct {
		path, method, origin, preflight string
		want                            int
	}{
		{"/example", "GET", "", "", 200},
		{"/missing", "GET", "", "", 404},
		{"/example", "GET", "http://localhost:5173", "", 200},
		{"/example", "GET", "http://other.example", "", 403},
		{"/example", "OPTIONS", "http://localhost:5173", "PATCH", 204},
		{"/example", "OPTIONS", "http://localhost:5173", "DELETE", 405},
	} {
		r := httptest.NewRequest(tc.method, tc.path, nil)
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Access-Control-Request-Method", tc.preflight)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatalf("%+v: status %d", tc, w.Code)
		}
		if tc.origin == "http://localhost:5173" && w.Header().Get("Access-Control-Allow-Origin") != tc.origin {
			t.Fatal("missing CORS permission")
		}
		if tc.want == 403 && w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatal("allowed rejected origin")
		}
	}
}

func TestRequestTimeout(t *testing.T) {
	s, _ := New(8080, 20*time.Millisecond, nil)
	finished := make(chan struct{})
	s.Router.HandleFunc("GET /slow", func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		close(finished)
	})
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/slow", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("timeout status %d", w.Code)
	}
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("handler deadline not canceled")
	}
}

func TestGracefulShutdown(t *testing.T) {
	s, _ := New(8080, time.Second, nil)
	entered, release := make(chan struct{}), make(chan struct{})
	s.Router.HandleFunc("GET /active", func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-release
		w.WriteHeader(200)
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, listener) }()
	response := make(chan error, 1)
	go func() {
		client := &http.Client{Timeout: 2 * time.Second}
		r, err := client.Get("http://" + listener.Addr().String() + "/active")
		if err == nil {
			r.Body.Close()
			if r.StatusCode != 200 {
				t.Errorf("response %d", r.StatusCode)
			}
		}
		response <- err
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("request did not start")
	}
	cancel()
	select {
	case err := <-done:
		close(release)
		t.Fatalf("shutdown did not drain request: %v", err)
	default:
	}
	close(release)
	if err := <-response; err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown did not finish")
	}
}

func TestInvalidConfigAndOccupiedPort(t *testing.T) {
	for _, port := range []int{0, 65536} {
		if _, err := New(port, time.Second, nil); err == nil {
			t.Fatal("accepted invalid port")
		}
	}
	if _, err := New(8080, 0, nil); err == nil {
		t.Fatal("accepted zero timeout")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	s, _ := New(listener.Addr().(*net.TCPAddr).Port, time.Second, nil)
	s.http.Addr = listener.Addr().String()
	if err := s.ListenAndServe(context.Background()); err == nil {
		t.Fatal("ignored occupied port")
	}
}
