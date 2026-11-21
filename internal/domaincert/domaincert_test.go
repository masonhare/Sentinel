package domaincert

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPrivateAddressUpdateRequiresOwnershipAndDoesNotAcceptTermsImplicitly(t *testing.T) {
	dir := t.TempDir()
	tokenPath := filepath.Join(dir, "token")
	if err := os.WriteFile(tokenPath, []byte("fake-private-token-for-test"), 0600); err != nil {
		t.Fatal(err)
	}
	requests := 0
	m := Manager{Config: Config{Hostname: "sentinel-unit-test.duckdns.org", TokenFile: tokenPath}, Directory: filepath.Join(dir, "tls"), Address: "192.168.1.20", Client: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		requests++
		if r.URL.Host != "www.duckdns.org" || r.URL.Query().Get("ip") != "192.168.1.20" || r.URL.Query().Get("token") != "fake-private-token-for-test" {
			t.Fatal("wrong update target")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("OK")), Header: make(http.Header)}, nil
	})}}
	err := m.Ensure(context.Background())
	if err == nil || !strings.Contains(err.Error(), "Subscriber Agreement") || requests != 1 {
		t.Fatal("unexpected issuance", err, requests)
	}
	if _, err = os.Stat(filepath.Join(m.Directory, "account.key")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("account created before agreement")
	}
	m.Address = "23.1.2.3"
	if err = m.Ensure(context.Background()); err == nil || requests != 1 {
		t.Fatal("accepted public listener")
	}
}

func TestProviderErrorsNeverExposeTokenOrQueryURL(t *testing.T) {
	m := Manager{Config: Config{Hostname: "unit-test.duckdns.org"}, Address: "192.168.1.2", Client: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		return nil, errors.New("private token in transport URL: " + r.URL.String())
	})}}
	err := m.update(context.Background(), "never-print-this-secret", nil)
	if err == nil || strings.Contains(err.Error(), "never-print") || strings.Contains(err.Error(), "token=") {
		t.Fatal("provider error exposed secret")
	}
}

func TestDNSChallengeUsesTXTOnlyAndCleansItsOwnRecord(t *testing.T) {
	var calls int
	m := Manager{Config: Config{Hostname: "unit-test.duckdns.org"}, Client: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		if q.Has("ip") {
			t.Fatal("TXT challenge changed the A record")
		}
		if calls == 0 && q.Get("txt") != "proof" {
			t.Fatal("missing TXT proof")
		}
		if calls == 1 && q.Get("clear") != "true" {
			t.Fatal("TXT cleanup not requested")
		}
		calls++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("OK")), Header: make(http.Header)}, nil
	})}, lookupTXT: func(_ context.Context, host string) ([]string, error) {
		if host != "_acme-challenge.unit-test.duckdns.org" {
			t.Fatal("wrong challenge name")
		}
		return []string{"proof"}, nil
	}}
	proof := "proof"
	if err := m.update(context.Background(), "test-token", &proof); err != nil {
		t.Fatal(err)
	}
	if err := m.waitTXT(context.Background(), proof); err != nil {
		t.Fatal(err)
	}
	empty := ""
	if err := m.update(context.Background(), "test-token", &empty); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	m.lookupTXT = func(context.Context, string) ([]string, error) { return nil, nil }
	if err := m.waitTXT(ctx, "missing"); err == nil {
		t.Fatal("ignored cancellation")
	}
}

func TestHostnamesAndMissingPrivateCredentials(t *testing.T) {
	for _, host := range []string{"localhost", "*.duckdns.org", "a.b.duckdns.org", "192.168.1.2", "name.duckdns.org.evil", "https://name.duckdns.org"} {
		if ValidHostname(host) {
			t.Fatal("accepted", host)
		}
	}
	if !ValidHostname("sent1nel.duckdns.org") {
		t.Fatal("rejected owned hostname")
	}
	m := Manager{Config: Config{Hostname: "sent1nel.duckdns.org", TokenFile: filepath.Join(t.TempDir(), "missing")}, Address: "192.168.1.2"}
	if err := m.Ensure(context.Background()); err == nil {
		t.Fatal("missing credentials accepted")
	}
}
