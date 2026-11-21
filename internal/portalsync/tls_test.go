package portalsync

import (
	"context"
	"crypto/tls"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPrivateCATrustDoesNotBypassCertificateValidation(t *testing.T) {
	f := setup(t, 1)
	endpoint := httptest.NewTLSServer(f.server)
	defer endpoint.Close()
	f.sender.URL = endpoint.URL + "/api/collector/sync"
	f.sender.Client = &http.Client{Timeout: 5 * time.Second}
	if err := f.sender.Once(context.Background()); err == nil {
		t.Fatal("untrusted server accepted")
	}
	ca := filepath.Join(t.TempDir(), "test-ca.crt")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: endpoint.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	if err := f.sender.TrustCA(ca); err != nil {
		t.Fatal(err)
	}
	if err := f.sender.Once(context.Background()); err != nil {
		t.Fatal("trusted HTTPS synchronization failed", err)
	}
	transport := f.sender.Client.Transport.(*http.Transport)
	if transport.TLSClientConfig.InsecureSkipVerify {
		t.Fatal("TLS validation disabled")
	}
	mismatch := transport.Clone()
	mismatch.TLSClientConfig = transport.TLSClientConfig.Clone()
	mismatch.TLSClientConfig.ServerName = "wrong.example.test"
	mismatch.TLSClientConfig.MinVersion = tls.VersionTLS12
	client := &http.Client{Transport: mismatch, Timeout: 5 * time.Second}
	if response, err := client.Get(endpoint.URL); err == nil {
		response.Body.Close()
		t.Fatal("wrong hostname accepted")
	} else if !strings.Contains(err.Error(), "certificate") {
		t.Fatal("expected identity verification error", err)
	}
}
