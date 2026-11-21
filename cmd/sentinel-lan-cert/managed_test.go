package main

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"os"
	"path/filepath"
	"testing"
)

func TestManagedCertificatesFollowDHCPWithoutChangingTrustedCA(t *testing.T) {
	dir := t.TempDir()
	if err := ensure(dir, "192.168.4.30"); err != nil {
		t.Fatal(err)
	}
	root, err := os.ReadFile(filepath.Join(dir, "sentinel-lan-ca.crt"))
	if err != nil {
		t.Fatal(err)
	}
	if err = ensure(dir, "10.0.1.25"); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(filepath.Join(dir, "sentinel-lan-ca.crt"))
	if err != nil || !bytes.Equal(root, after) {
		t.Fatal("DHCP changed the CA", err)
	}
	pair, err := tls.LoadX509KeyPair(filepath.Join(dir, "server.crt"), filepath.Join(dir, "server.key"))
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(root) {
		t.Fatal("invalid CA")
	}
	if _, err = leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: "10.0.1.25"}); err != nil {
		t.Fatal(err)
	}
	if err = leaf.VerifyHostname("192.168.4.30"); err == nil {
		t.Fatal("retired IP still certified")
	}
	before := pair.Certificate[0]
	if err = ensure(dir, "10.0.1.25"); err != nil {
		t.Fatal(err)
	}
	pair, err = tls.LoadX509KeyPair(filepath.Join(dir, "server.crt"), filepath.Join(dir, "server.key"))
	if err != nil || !bytes.Equal(before, pair.Certificate[0]) {
		t.Fatal("unnecessary renewal", err)
	}
	if err = ensure(dir, "8.8.8.8"); err == nil {
		t.Fatal("accepted public IP")
	}
}
