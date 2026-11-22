// Package domaincert obtains publicly trusted certificates using LAN-only DNS validation.
package domaincert

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/acme"
	"project-sentinel/internal/cleanup"
)

var hostnamePattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.duckdns\.org$`)

// Config contains public identifiers and paths; the DNS token stays in its private file.
type Config struct {
	Hostname    string `json:"hostname"`
	TokenFile   string `json:"tokenFile"`
	AcceptTerms bool   `json:"acceptACMETerms"`
}

// ValidHostname restricts this provider to one explicitly owned DuckDNS hostname.
func ValidHostname(host string) bool { return hostnamePattern.MatchString(host) }

// Manager maintains one certificate and its DNS records without opening an HTTP challenge listener.
type Manager struct {
	Config    Config
	Directory string
	Address   string
	Client    *http.Client
	lookupTXT func(context.Context, string) ([]string, error)
}

func atomicFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".domain-cert-*")
	if err != nil {
		return err
	}
	defer cleanup.Remove(f.Name())
	_, err = f.Write(data)
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func privateKey(path string) (*ecdsa.PrivateKey, error) {
	raw, err := os.ReadFile(path)
	if err == nil {
		block, _ := pem.Decode(raw)
		if block == nil {
			return nil, errors.New("invalid saved ACME key")
		}
		parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, err
		}
		key, ok := parsed.(*ecdsa.PrivateKey)
		if !ok {
			return nil, errors.New("unsupported saved ACME key")
		}
		return key, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	if err = atomicFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})); err != nil {
		return nil, err
	}
	return key, nil
}

func (m *Manager) update(ctx context.Context, token string, txt *string) error {
	values := url.Values{"domains": {strings.TrimSuffix(m.Config.Hostname, ".duckdns.org")}, "token": {token}}
	if txt == nil {
		values.Set("ip", m.Address)
	} else {
		values.Set("txt", *txt)
		if *txt == "" {
			values.Set("clear", "true")
		}
	}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://www.duckdns.org/update?"+values.Encode(), nil)
	if err != nil {
		return errors.New("invalid DuckDNS request")
	}
	res, err := m.Client.Do(req)
	if err != nil {
		return errors.New("DuckDNS request failed; check internet connectivity and provider availability")
	}
	defer cleanup.Close(res.Body)
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1024))
	if err != nil || res.StatusCode != 200 || strings.TrimSpace(string(raw)) != "OK" {
		return errors.New("DuckDNS rejected the update; check hostname ownership and the private token file")
	}
	return nil
}

func (m *Manager) waitTXT(ctx context.Context, expected string) error {
	lookup := m.lookupTXT
	if lookup == nil {
		lookup = net.DefaultResolver.LookupTXT
	}
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return errors.New("DNS verification timed out; check TXT propagation and retry later")
		case <-timer.C:
			values, err := lookup(ctx, "_acme-challenge."+m.Config.Hostname)
			if err == nil {
				for _, v := range values {
					if v == expected {
						return nil
					}
				}
			}
			timer.Reset(3 * time.Second)
		}
	}
}

// Ensure updates only the private-address A record and renews certificates when needed.
// Public CA trust is verified before any certificate replaces the current PEM file.
func (m *Manager) Ensure(ctx context.Context) error {
	if !ValidHostname(m.Config.Hostname) {
		return errors.New("configure one registered hostname ending in .duckdns.org")
	}
	ip := net.ParseIP(m.Address)
	if ip == nil || ip.To4() == nil || !ip.IsPrivate() {
		return errors.New("public HTTPS requires an active private LAN IPv4 address")
	}
	if m.Client == nil {
		m.Client = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirect refused") }}
	}
	raw, err := os.ReadFile(m.Config.TokenFile)
	if err != nil {
		return errors.New("save your DuckDNS token in the configured private token file")
	}
	token := strings.TrimSpace(string(raw))
	if len(token) < 16 || len(token) > 1024 || strings.ContainsAny(token, "\r\n\x00") {
		return errors.New("DuckDNS token file is empty or invalid")
	}
	if err = m.update(ctx, token, nil); err != nil {
		return err
	}
	if err = os.MkdirAll(m.Directory, 0700); err != nil {
		return err
	}
	path := filepath.Join(m.Directory, "portal.pem")
	if validCertificate(path, m.Config.Hostname, 14*24*time.Hour) == nil {
		return nil
	}
	if !m.Config.AcceptTerms {
		return errors.New("certificate issuance requires accepting the Let's Encrypt Subscriber Agreement in public-https.json")
	}
	key, err := privateKey(filepath.Join(m.Directory, "account.key"))
	if err != nil {
		return err
	}
	client := &acme.Client{Key: key, DirectoryURL: acme.LetsEncryptURL, HTTPClient: m.Client, UserAgent: "Project-Sentinel LAN portal"}
	if _, err = client.Register(ctx, &acme.Account{}, acme.AcceptTOS); err != nil && !errors.Is(err, acme.ErrAccountAlreadyExists) {
		return errors.New("ACME account registration failed; check connectivity or certificate-authority status")
	}
	order, err := client.AuthorizeOrder(ctx, acme.DomainIDs(m.Config.Hostname))
	if err != nil {
		return errors.New("certificate order failed; check CA availability and issuance limits")
	}
	for _, authorization := range order.AuthzURLs {
		auth, err := client.GetAuthorization(ctx, authorization)
		if err != nil {
			return errors.New("could not retrieve certificate authorization")
		}
		if auth.Status == acme.StatusValid {
			continue
		}
		var selected *acme.Challenge
		for _, challenge := range auth.Challenges {
			if challenge.Type == "dns-01" {
				selected = challenge
				break
			}
		}
		if selected == nil {
			return errors.New("CA did not offer DNS verification")
		}
		record, err := client.DNS01ChallengeRecord(selected.Token)
		if err != nil {
			return err
		}
		if err = m.update(ctx, token, &record); err != nil {
			return err
		}
		// Cleanup has its own deadline even if issuance was cancelled.
		err = func() error {
			defer func() {
				clearCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer cancel()
				empty := ""
				cleanup.Report(m.update(clearCtx, token, &empty))
			}()
			waitCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
			defer cancel()
			if err := m.waitTXT(waitCtx, record); err != nil {
				return err
			}
			if _, err := client.Accept(ctx, selected); err != nil {
				return errors.New("CA refused DNS verification")
			}
			if _, err := client.WaitAuthorization(ctx, authorization); err != nil {
				return errors.New("CA could not validate the public DNS TXT record")
			}
			return nil
		}()
		if err != nil {
			return err
		}
	}
	if _, err = client.WaitOrder(ctx, order.URI); err != nil {
		return errors.New("certificate order did not become ready")
	}
	serverKey, err := privateKey(filepath.Join(m.Directory, "server.key"))
	if err != nil {
		return err
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{DNSNames: []string{m.Config.Hostname}}, serverKey)
	if err != nil {
		return err
	}
	chain, _, err := client.CreateOrderCert(ctx, order.FinalizeURL, csr, true)
	if err != nil {
		return errors.New("certificate issuance failed")
	}
	var bundle []byte
	for _, der := range chain {
		bundle = append(bundle, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})...)
	}
	private, err := x509.MarshalPKCS8PrivateKey(serverKey)
	if err != nil {
		return err
	}
	bundle = append(bundle, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private})...)
	staged := filepath.Join(m.Directory, "pending.pem")
	if err = atomicFile(staged, bundle); err != nil {
		return err
	}
	defer cleanup.Remove(staged)
	if err = validCertificate(staged, m.Config.Hostname, 0); err != nil {
		return errors.New("issued certificate did not pass hostname, key and public trust validation")
	}
	return os.Rename(staged, path)
}

func validCertificate(path, host string, remaining time.Duration) error {
	pair, err := tls.LoadX509KeyPair(path, path)
	if err != nil {
		return err
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return err
	}
	if time.Until(leaf.NotAfter) <= remaining {
		return errors.New("certificate requires renewal")
	}
	pool := x509.NewCertPool()
	for _, der := range pair.Certificate[1:] {
		c, err := x509.ParseCertificate(der)
		if err != nil {
			return err
		}
		pool.AddCert(c)
	}
	_, err = leaf.Verify(x509.VerifyOptions{DNSName: host, Intermediates: pool})
	return err
}
