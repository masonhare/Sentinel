package portal

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
)

const SentinelSender = "sentinelnet.noreply@gmail.com"

type managedSender struct {
	Address string `json:"address,omitempty"`
	Cipher  string `json:"secret"`
}

// ConfigureManagedSender loads the operator-owned sender. Only the exact Sentinel
// mailbox can be migrated; recipient lists and workspace preferences stay isolated.
// No credentials are returned to HTTP clients or written into workspace outboxes.
func (e *EmailService) ConfigureManagedSender(dir string, legacyDirs ...string) error {
	if e.server != nil && e.server.demoEmail() {
		e.managed = true
		e.senderAddress = "demo@sentinel.example"
		e.senderPassword = "demo-preview-only"
		return os.MkdirAll(e.demoMailDir, 0700)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	keyPath := filepath.Join(dir, "sender.key")
	key, err := os.ReadFile(keyPath)
	if errors.Is(err, os.ErrNotExist) {
		// Reuse the already generated cryptographic key, in a separate operator store.
		key = append([]byte(nil), e.key...)
		err = os.WriteFile(keyPath, key, 0600)
	}
	if err != nil {
		return err
	}
	if len(key) != 32 {
		return errors.New("invalid service sender encryption key")
	}
	protector := &EmailService{key: key}
	e.managed = true
	path := filepath.Join(dir, "sender.json")
	raw, err := os.ReadFile(path)
	var saved managedSender
	if err == nil {
		if err = json.Unmarshal(raw, &saved); err != nil {
			return errors.New("invalid service sender configuration")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	} else {
		for _, source := range legacyDirs {
			password, foundErr := migratedSenderPassword(source)
			if foundErr != nil {
				return foundErr
			}
			if password == "" {
				continue
			}
			saved.Cipher, err = protector.seal("service-sender", password)
			if err != nil {
				return err
			}
			break
		}
		raw, err = json.Marshal(saved)
		if err != nil {
			return err
		}
		if err = os.WriteFile(path, raw, 0600); err != nil {
			return err
		}
	}
	if saved.Address == "" {
		saved.Address = SentinelSender
	}
	if address := strings.TrimSpace(os.Getenv("SENTINEL_SENDER_ADDRESS")); address != "" && address != saved.Address {
		if os.Getenv("SENTINEL_SENDER_APP_PASSWORD") == "" {
			return errors.New("changing the sender requires that mailbox's app password")
		}
		saved.Address = address
	}
	parsed, addressErr := mail.ParseAddress(saved.Address)
	if addressErr != nil || parsed.Address != saved.Address || !strings.HasSuffix(saved.Address, "@gmail.com") {
		return errors.New("service sender must be a Gmail address without a display name")
	}
	e.senderAddress = saved.Address
	e.senderPassword, err = protector.unseal("service-sender", saved.Cipher)
	if err != nil {
		return errors.New("cannot decrypt service sender credential")
	}
	// An operator may provision or rotate the credential without involving managers.
	if password := os.Getenv("SENTINEL_SENDER_APP_PASSWORD"); password != "" {
		e.senderPassword = strings.Join(strings.Fields(password), "")
		saved.Cipher, err = protector.seal("service-sender", e.senderPassword)
		if err != nil {
			return err
		}
		raw, err = json.Marshal(saved)
		if err != nil {
			return err
		}
		if err = os.WriteFile(path, raw, 0600); err != nil {
			return err
		}
	}
	return nil
}

func migratedSenderPassword(dir string) (string, error) {
	dbPath := filepath.Join(dir, "portal.db")
	if _, err := os.Stat(dbPath); errors.Is(err, os.ErrNotExist) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	key, err := os.ReadFile(filepath.Join(dir, "email-encryption.key"))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath)+"?mode=ro")
	if err != nil {
		return "", err
	}
	defer db.Close()
	var exists int
	if err = db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='portal_email_config'`).Scan(&exists); err != nil {
		return "", err
	}
	if exists == 0 {
		return "", nil
	}
	rows, err := db.Query(`SELECT workspace,value FROM portal_email_config ORDER BY workspace`)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var ws, raw string
		if err = rows.Scan(&ws, &raw); err != nil {
			return "", err
		}
		var c savedEmail
		if err = json.Unmarshal([]byte(raw), &c); err != nil {
			return "", err
		}
		if c.From != SentinelSender || c.Username != SentinelSender || c.Host != "smtp.gmail.com" || c.Cipher == "" {
			continue
		}
		password, err := (&EmailService{key: key}).unseal(ws, c.Cipher)
		if err != nil {
			return "", errors.New("cannot migrate saved Sentinel sender credential")
		}
		if password != "" {
			return password, nil
		}
	}
	return "", rows.Err()
}
func (e *EmailService) applySender(c *savedEmail) {
	if !e.managed {
		return
	}
	c.Host = "smtp.gmail.com"
	c.Port = 587
	c.Transport = "starttls"
	c.From = e.managedSenderAddress()
	c.Username = e.managedSenderAddress()
	c.SenderName = "Sentinel"
	c.Cipher = ""
}

func (e *EmailService) managedSenderAddress() string {
	if e.senderAddress == "" {
		return SentinelSender
	}
	return e.senderAddress
}

// SenderReady reports configuration presence, not a delivery or authentication test.
func (e *EmailService) SenderReady() bool { return e.managed && e.senderPassword != "" }

// PrepareManagedSender provisions only the local operator store, without sending.
func PrepareManagedSender(dir string, legacyDirs ...string) (bool, error) {
	// Use the source encryption key if available; otherwise create a new random key.
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return false, err
	}
	e := &EmailService{key: key}
	err := e.ConfigureManagedSender(dir, legacyDirs...)
	return e.SenderReady(), err
}
