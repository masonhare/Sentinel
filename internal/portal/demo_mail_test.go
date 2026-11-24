package portal

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDemoMailNeverCallsTransportAndKeepsOwnerScopedPreviews(t *testing.T) {
	f := emailSetup(t)
	ctx := context.Background()
	// Queue using an old real-sender configuration before switching the server.
	id, err := f.e.queue(ctx, f.ws, f.c, "test", "", "demo-test", "Demo test", "Preview body", []string{f.owner.Email}, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.h.DesktopMode = "demo"
	f.e, err = OpenEmailService(f.h, f.keyPath)
	if err != nil {
		t.Fatal(err)
	}
	f.h.Email = f.e
	missingSender := filepath.Join(t.TempDir(), "not-created")
	if err = f.e.ConfigureManagedSender(missingSender); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(missingSender); !os.IsNotExist(err) {
		t.Fatal("demo accessed real sender storage")
	}
	f.e.Send = func(context.Context, EmailConfig, string, []string, []byte) error {
		t.Fatal("demo called SMTP")
		return nil
	}
	if !f.e.deliver(ctx) {
		t.Fatal("demo queue did not progress")
	}
	history, err := f.e.deliveries(ctx, f.ws)
	if err != nil || len(history) != 1 || history[0].State != "simulated" {
		t.Fatal(history, err)
	}
	b := logged(t, f.s, f.owner)
	w := request(f.h, b, "GET", "/api/email/preview?id="+id, f.ws, nil, true)
	var preview struct{ Text string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &preview) != nil || preview.Text != "Preview body" {
		t.Fatal(w.Code, w.Body.String())
	}
	other := registerTest(t, f.s, "other-preview@example.test")
	w = request(f.h, logged(t, f.s, other), "GET", "/api/email/preview?id="+id, own(t, f.s, other), nil, true)
	if w.Code != 404 {
		t.Fatal("other workspace read preview", w.Code)
	}
	files, err := filepath.Glob(filepath.Join(f.e.demoMailDir, "*.eml"))
	if err != nil || len(files) != 1 {
		t.Fatal("missing local message", files, err)
	}
}

func TestDemoPasswordResetStaysLocalAndLinkStillWorks(t *testing.T) {
	f := emailSetup(t)
	f.h.DemoAccounts = true
	f.h.PublicURL = "https://demo.example.test"
	var err error
	f.e, err = OpenEmailService(f.h, f.keyPath)
	if err != nil {
		t.Fatal(err)
	}
	f.h.Email = f.e
	if err = f.e.ConfigureManagedSender(filepath.Join(t.TempDir(), "unused")); err != nil {
		t.Fatal(err)
	}
	f.e.Send = func(context.Context, EmailConfig, string, []string, []byte) error {
		t.Fatal("reset called SMTP")
		return nil
	}
	token := requestRecovery(t, f)
	if !f.e.deliverPasswordReset(context.Background()) {
		t.Fatal("reset did not progress")
	}
	var state string
	if err = f.s.db.QueryRow(`SELECT state FROM portal_password_resets`).Scan(&state); err != nil || state != "simulated" {
		t.Fatal(state, err)
	}
	files, _ := filepath.Glob(filepath.Join(f.e.demoMailDir, "*.eml"))
	if len(files) != 1 {
		t.Fatal("missing reset preview")
	}
	wire, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	_, text, _ := emailText(t, wire)
	if !strings.Contains(text, token) {
		t.Fatal("preview missing usable reset link")
	}
	if err = f.s.resetPassword(context.Background(), token, "new-demo-password-123"); err != nil {
		t.Fatal(err)
	}
}
