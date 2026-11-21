package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"project-sentinel/internal/cleanup"
	"time"
)

// ensure reissues address-specific certificates under the same local CA so
// clients need not install another trust certificate after each DHCP change.
func ensure(dir, host string) error {
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsPrivate() || ip.To4() == nil {
		return errors.New("supply a private LAN IPv4 address")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	caPath, keyPath := filepath.Join(dir, "sentinel-lan-ca.crt"), filepath.Join(dir, "ca.key")
	_, caErr := os.Stat(caPath)
	_, keyErr := os.Stat(keyPath)
	if errors.Is(caErr, os.ErrNotExist) && errors.Is(keyErr, os.ErrNotExist) {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return err
		}
		serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
		if err != nil {
			return err
		}
		now := time.Now()
		root := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "Sentinel local LAN CA"}, NotBefore: now.Add(-5 * time.Minute), NotAfter: now.Add(365 * 24 * time.Hour), IsCA: true, BasicConstraintsValid: true, MaxPathLenZero: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign, PermittedDNSDomainsCritical: true, PermittedDNSDomains: []string{"localhost"}}
		for _, cidr := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "127.0.0.0/8", "::1/128"} {
			_, network, err := net.ParseCIDR(cidr)
			if err != nil {
				return err
			}
			root.PermittedIPRanges = append(root.PermittedIPRanges, network)
		}
		der, err := x509.CreateCertificate(rand.Reader, root, root, &key.PublicKey, key)
		if err != nil {
			return err
		}
		private, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			return err
		}
		if err = atomicPEM(keyPath, "PRIVATE KEY", private); err != nil {
			return err
		}
		if err = atomicPEM(caPath, "CERTIFICATE", der); err != nil {
			return err
		}
	} else if caErr != nil || keyErr != nil {
		return errors.New("local LAN CA is incomplete or unavailable; preserve its files and restore the matching CA/key")
	}
	pair, err := tls.LoadX509KeyPair(caPath, keyPath)
	if err != nil {
		return err
	}
	ca, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return err
	}
	if time.Until(ca.NotAfter) < 24*time.Hour {
		return errors.New("local LAN CA is expiring; create and trust a replacement CA before continuing")
	}
	certPath, serverKeyPath := filepath.Join(dir, "server.crt"), filepath.Join(dir, "server.key")
	if current, err := tls.LoadX509KeyPair(certPath, serverKeyPath); err == nil {
		leaf, err := x509.ParseCertificate(current.Certificate[0])
		pool := x509.NewCertPool()
		pool.AddCert(ca)
		if err == nil && time.Until(leaf.NotAfter) > 24*time.Hour {
			if _, err = leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: host}); err == nil {
				return nil
			}
		}
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return err
	}
	now := time.Now()
	until := now.Add(30 * 24 * time.Hour)
	if until.After(ca.NotAfter) {
		until = ca.NotAfter
	}
	leaf := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "Sentinel LAN portal"}, NotBefore: now.Add(-5 * time.Minute), NotAfter: until, IPAddresses: []net.IP{ip, net.ParseIP("127.0.0.1"), net.ParseIP("::1")}, DNSNames: []string{"localhost"}, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, leaf, ca, &key.PublicKey, pair.PrivateKey)
	if err != nil {
		return err
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	if err = atomicPEM(serverKeyPath, "PRIVATE KEY", private); err != nil {
		return err
	}
	if err = atomicPEM(certPath, "CERTIFICATE", der); err != nil {
		return err
	}
	fmt.Printf("LAN HTTPS certificate updated for %s.\nTrust this public CA once on connecting devices: %s\nThe same CA is reused after future IP changes. Private keys stay on the host.\n", host, caPath)
	return nil
}

func atomicPEM(path, kind string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".tls-*")
	if err != nil {
		return err
	}
	defer cleanup.Remove(f.Name())
	err = pem.Encode(f, &pem.Block{Type: kind, Bytes: data})
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
