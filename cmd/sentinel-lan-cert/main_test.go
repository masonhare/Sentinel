package main

import (
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"
)

func TestLANCertificateChainIdentityAndPrivateSigningKey(t *testing.T) {
	dir := t.TempDir()
	if err := create(dir, "192.168.4.30"); err != nil {
		t.Fatal(err)
	}
	read := func(name string) *x509.Certificate {
		raw, e := os.ReadFile(filepath.Join(dir, name))
		if e != nil {
			t.Fatal(e)
		}
		block, _ := pem.Decode(raw)
		if block == nil {
			t.Fatal("missing certificate")
		}
		c, e := x509.ParseCertificate(block.Bytes)
		if e != nil {
			t.Fatal(e)
		}
		return c
	}
	root, leaf := read("sentinel-lan-ca.crt"), read("server.crt")
	pool := x509.NewCertPool()
	pool.AddCert(root)
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: "192.168.4.30"}); err != nil {
		t.Fatal(err)
	}
	if len(leaf.AuthorityKeyId) == 0 || len(root.SubjectKeyId) == 0 {
		t.Fatal("certificate key identifiers missing")
	}
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: "192.168.4.31"}); err == nil {
		t.Fatal("certificate trusted for another host")
	}
	files, _ := os.ReadDir(dir)
	if len(files) != 3 {
		t.Fatal("CA signing key must not be saved")
	}
	if err := create(dir, "192.168.4.30"); err == nil {
		t.Fatal("existing certificate silently replaced")
	}
}
