package portal

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManagedSenderCannotBeChangedByWorkspaceOwner(t *testing.T) {
	t.Run("default", func(t *testing.T) { checkManagedSender(t, SentinelSender) })
	t.Run("operator Gmail", func(t *testing.T) { checkManagedSender(t, "operator.sender@gmail.com") })
}

func checkManagedSender(t *testing.T, sender string) {
	f := emailSetup(t)
	t.Setenv("SENTINEL_SENDER_ADDRESS", sender)
	t.Setenv("SENTINEL_SENDER_APP_PASSWORD", "service-test-password")
	dir := t.TempDir()
	if err := f.e.ConfigureManagedSender(dir); err != nil {
		t.Fatal(err)
	}
	b := logged(t, f.s, f.owner)
	res := request(f.h, b, "GET", "/api/email/settings", f.ws, nil, false)
	if res.Code != 200 || !strings.Contains(res.Body.String(), sender) || strings.Contains(res.Body.String(), "service-test-password") || strings.Contains(res.Body.String(), "smtp.gmail.com") {
		t.Fatal("sender state exposed or wrong", res.Code)
	}
	var state struct {
		Config      EmailConfig
		SenderReady bool
	}
	if err := json.Unmarshal(res.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if !state.SenderReady {
		t.Fatal("sender not ready")
	}
	c := state.Config
	for _, mutate := range []func(*EmailConfig){func(c *EmailConfig) { c.From = "other@example.test" }, func(c *EmailConfig) { c.Host = "attacker.test" }, func(c *EmailConfig) { c.Username = "other" }, func(c *EmailConfig) { c.Port = 2525 }, func(c *EmailConfig) { c.Transport = "plain" }, func(c *EmailConfig) { c.SenderName = "Impersonator" }} {
		bad := c
		mutate(&bad)
		if got := request(f.h, b, "POST", "/api/email/settings", f.ws, map[string]any{"config": bad}, true); got.Code != 403 {
			t.Fatal("owner changed sender", got.Code)
		}
	}
	for _, extra := range []map[string]any{{"config": c, "password": "changed"}, {"config": c, "clearPassword": true}} {
		if got := request(f.h, b, "POST", "/api/email/settings", f.ws, extra, true); got.Code != 403 {
			t.Fatal("owner changed password", got.Code)
		}
	}
	c.ReplyTo = "new-manager@example.test"
	if got := request(f.h, b, "POST", "/api/email/settings", f.ws, map[string]any{"config": c}, true); got.Code != 200 {
		t.Fatal(got.Code, got.Body.String())
	}
	loaded, err := f.e.load(context.Background(), f.ws)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.From != sender || loaded.Cipher != "" || loaded.ReplyTo != c.ReplyTo {
		t.Fatal("wrong effective preferences")
	}
	f.e.Send = func(_ context.Context, config EmailConfig, password string, _ []string, wire []byte) error {
		if config.From != sender || config.Username != sender || password != "service-test-password" || !strings.Contains(string(wire), c.ReplyTo) {
			t.Fatal("wrong service sender or reply routing")
		}
		return nil
	}
	id, err := f.e.queue(context.Background(), f.ws, loaded, "test", "", "managed-test", "Test", "Test", []string{c.ReplyTo}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var raw string
	if err = f.s.db.QueryRow(`SELECT settings FROM portal_email_deliveries WHERE id=?`, id).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, "service-test-password") || strings.Contains(raw, "secret") {
		t.Fatal("sender credential copied into workspace queue")
	}
	if !f.e.deliver(context.Background()) {
		t.Fatal("did not dispatch")
	}
	got := request(f.h, b, "POST", "/api/email/settings/reset", f.ws, map[string]string{"confirmation": "RESET EMAIL SETTINGS"}, true)
	if got.Code != 200 || !f.e.SenderReady() {
		t.Fatal("reset removed service sender", got.Code)
	}
	t.Setenv("SENTINEL_SENDER_APP_PASSWORD", "")
	t.Setenv("SENTINEL_SENDER_ADDRESS", "")
	other := &EmailService{key: f.e.key}
	if err = other.ConfigureManagedSender(dir); err != nil || !other.SenderReady() || other.senderPassword != "service-test-password" || other.managedSenderAddress() != sender {
		t.Fatal("sender did not persist", err)
	}
	for _, name := range []string{"sender.json", "sender.key"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "service-test-password") {
			t.Fatal("plaintext secret stored")
		}
	}
}

func TestManagedSenderRejectsUnsupportedAddressAndCredentialReuse(t *testing.T) {
	f := emailSetup(t)
	dir := t.TempDir()
	t.Setenv("SENTINEL_SENDER_APP_PASSWORD", "original-password")
	t.Setenv("SENTINEL_SENDER_ADDRESS", "")
	if err := f.e.ConfigureManagedSender(dir); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SENTINEL_SENDER_APP_PASSWORD", "")
	t.Setenv("SENTINEL_SENDER_ADDRESS", "another@gmail.com")
	if err := f.e.ConfigureManagedSender(dir); err == nil {
		t.Fatal("allowed changing mailbox without its credential")
	}
	t.Setenv("SENTINEL_SENDER_APP_PASSWORD", "replacement-password")
	for _, address := range []string{"sender@example.com", "Sender <sender@gmail.com>", "invalid"} {
		t.Setenv("SENTINEL_SENDER_ADDRESS", address)
		if err := f.e.ConfigureManagedSender(dir); err == nil {
			t.Fatal("accepted unsupported sender", address)
		}
	}
	t.Setenv("SENTINEL_SENDER_ADDRESS", "")
	t.Setenv("SENTINEL_SENDER_APP_PASSWORD", "")
	if err := f.e.ConfigureManagedSender(dir); err != nil || f.e.managedSenderAddress() != SentinelSender || f.e.senderPassword != "original-password" {
		t.Fatal("rejected setup modified saved credentials", err)
	}
}

func TestManagedSenderMissingCredentialCannotQueue(t *testing.T) {
	f := emailSetup(t)
	t.Setenv("SENTINEL_SENDER_APP_PASSWORD", "")
	if err := f.e.ConfigureManagedSender(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	c, err := f.e.load(context.Background(), f.ws)
	if err != nil {
		t.Fatal(err)
	}
	if c.From != SentinelSender || c.Cipher != "" {
		t.Fatal("workspace credential used")
	}
	if _, err = f.e.queue(context.Background(), f.ws, c, "test", "", "missing", "Test", "Test", c.Alerts, nil); err == nil {
		t.Fatal("queued with missing service sender")
	}
}

func TestManagedSenderMigratesOnlyExactSentinelMailbox(t *testing.T) {
	f := emailSetup(t)
	t.Setenv("SENTINEL_SENDER_APP_PASSWORD", "")
	source := t.TempDir()
	db, err := Open(filepath.Join(source, "portal.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	h := New(db, nil, nil)
	legacy, err := OpenEmailService(h, filepath.Join(source, "email-encryption.key"))
	if err != nil {
		t.Fatal(err)
	}
	c := f.c
	c.From = SentinelSender
	c.Username = SentinelSender
	c.Host = "smtp.gmail.com"
	c.Cipher, err = legacy.seal("clinic", "old-app-password")
	if err != nil {
		t.Fatal(err)
	}
	if err = legacy.save(context.Background(), "clinic", c); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err = f.e.ConfigureManagedSender(dir, source); err != nil || f.e.senderPassword != "old-app-password" {
		t.Fatal("migration failed", err)
	}
	c.From = "unrelated@gmail.com"
	if err = legacy.save(context.Background(), "clinic", c); err != nil {
		t.Fatal(err)
	}
	other := &EmailService{key: f.e.key}
	if err = other.ConfigureManagedSender(t.TempDir(), source); err != nil || other.SenderReady() {
		t.Fatal("migrated unrelated mailbox", err)
	}
}
