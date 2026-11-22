package portal

import (
	"context"
	"errors"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func recoverySetup(t *testing.T) *emailTest {
	t.Helper()
	f := emailSetup(t)
	f.h.PublicURL = "https://sentinel.example.test:8443"
	t.Setenv("SENTINEL_SENDER_ADDRESS", "")
	t.Setenv("SENTINEL_SENDER_APP_PASSWORD", "fake-recovery-password")
	if err := f.e.ConfigureManagedSender(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	return f
}

func recoveryToken(t *testing.T, f *emailTest) string {
	t.Helper()
	var encrypted string
	if err := f.s.db.QueryRow(`SELECT wire FROM portal_password_resets WHERE user_id=? ORDER BY created DESC LIMIT 1`, f.owner.ID).Scan(&encrypted); err != nil {
		t.Fatal(err)
	}
	wire, err := f.e.unseal("password-reset", encrypted)
	if err != nil {
		t.Fatal(err)
	}
	_, text, _ := emailText(t, []byte(wire))
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, f.h.PublicURL+"/#reset=") {
			u, err := url.Parse(strings.TrimSpace(line))
			if err != nil {
				t.Fatal(err)
			}
			return strings.TrimPrefix(u.Fragment, "reset=")
		}
	}
	t.Fatal("missing reset link")
	return ""
}

func requestRecovery(t *testing.T, f *emailTest) string {
	t.Helper()
	w := request(f.h, browser{}, "POST", "/api/portal/forgot-password", "", map[string]string{"email": f.owner.Email}, false)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return recoveryToken(t, f)
}

func TestPasswordRecoveryEmailAndSingleUseSessionRevocation(t *testing.T) {
	f := recoverySetup(t)
	ctx := context.Background()
	a, b := logged(t, f.s, f.owner), logged(t, f.s, f.owner)
	other := registerTest(t, f.s, "other-recovery@example.test")
	token := requestRecovery(t, f)
	var stored, wire string
	if err := f.s.db.QueryRow(`SELECT token,wire FROM portal_password_resets`).Scan(&stored, &wire); err != nil {
		t.Fatal(err)
	}
	if stored != hash(token) || strings.Contains(wire, token) {
		t.Fatal("reset secret stored unprotected")
	}
	unknown := request(f.h, browser{}, "POST", "/api/portal/forgot-password", "", map[string]string{"email": "unknown@example.test"}, false)
	known := request(f.h, browser{}, "POST", "/api/portal/forgot-password", "", map[string]string{"email": f.owner.Email}, false)
	if unknown.Code != 200 || unknown.Body.String() != known.Body.String() || strings.Contains(known.Body.String(), token) {
		t.Fatal("account existence or token exposed")
	}
	var count int
	_ = f.s.db.QueryRow(`SELECT count(*) FROM portal_password_resets`).Scan(&count)
	if count != 1 {
		t.Fatal("unknown account queued or cooldown failed", count)
	}
	sent := 0
	f.e.Send = func(_ context.Context, c EmailConfig, p string, to []string, data []byte) error {
		sent++
		_, text, _ := emailText(t, data)
		if len(to) != 1 || to[0] != f.owner.Email || c.From != SentinelSender || p != "fake-recovery-password" || !strings.Contains(text, token) {
			t.Fatal("wrong recovery delivery")
		}
		return nil
	}
	if !f.e.deliverPasswordReset(ctx) || f.e.deliverPasswordReset(ctx) || sent != 1 {
		t.Fatal("delivery repeated or missing")
	}
	if _, err := f.s.Login(ctx, f.owner.Email, testPassword); err != nil {
		t.Fatal("request changed password")
	}
	weak := request(f.h, browser{}, "POST", "/api/portal/reset-password", "", map[string]string{"token": token, "newPassword": "short"}, false)
	if weak.Code != 400 {
		t.Fatal("weak password allowed")
	}
	newPassword := "replacement-password-for-recovery"
	w := request(f.h, browser{}, "POST", "/api/portal/reset-password", "", map[string]string{"token": token, "newPassword": newPassword}, false)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, err := f.s.Login(ctx, f.owner.Email, newPassword); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Login(ctx, f.owner.Email, testPassword); err == nil {
		t.Fatal("old password survived")
	}
	for _, session := range []browser{a, b} {
		if w := request(f.h, session, "GET", "/api/portal/me", "", nil, false); w.Code != 401 {
			t.Fatal("session survived")
		}
	}
	if _, err := f.s.Login(ctx, other.Email, testPassword); err != nil {
		t.Fatal("changed another account")
	}
	if err := f.s.resetPassword(ctx, token, "another-new-password"); !errors.Is(err, ErrDenied) {
		t.Fatal("reset reused", err)
	}
}

func TestPasswordRecoveryExpiryPasswordChangesDeletionAndRestart(t *testing.T) {
	for _, action := range []string{"expiry", "password change", "delete", "disabled", "restart"} {
		t.Run(action, func(t *testing.T) {
			f := recoverySetup(t)
			ctx := context.Background()
			token := requestRecovery(t, f)
			switch action {
			case "expiry":
				f.now = f.now.Add(30 * time.Minute)
			case "password change":
				if err := f.s.ChangePassword(ctx, f.owner, testPassword, "changed-password-for-test"); err != nil {
					t.Fatal(err)
				}
			case "delete":
				if _, err := f.s.DeleteAccount(ctx, f.owner, testPassword); err != nil {
					t.Fatal(err)
				}
			case "disabled":
				if _, err := f.s.db.Exec(`INSERT INTO portal_disabled VALUES(?)`, f.owner.ID); err != nil {
					t.Fatal(err)
				}
			case "restart":
				// Re-open the email service with the same encryption key and database.
				service, err := OpenEmailService(f.h, f.keyPath)
				if err != nil {
					t.Fatal(err)
				}
				service.managed = true
				service.senderPassword = "fake-recovery-password"
				service.Send = func(context.Context, EmailConfig, string, []string, []byte) error { return nil }
				if !service.deliverPasswordReset(ctx) {
					t.Fatal("pending mail did not survive restart")
				}
				if err = f.s.resetPassword(ctx, token, "password-after-restart"); err != nil {
					t.Fatal(err)
				}
				return
			}
			if err := f.s.resetPassword(ctx, token, "new-password-for-test"); !errors.Is(err, ErrDenied) {
				t.Fatal("invalid recovery accepted", err)
			}
		})
	}
}

func TestPasswordRecoveryOriginConfigurationAndRateLimits(t *testing.T) {
	f := recoverySetup(t)
	r := httptest.NewRequest("POST", "http://sentinel.test/api/portal/forgot-password", strings.NewReader(`{"email":"manager@example.test"}`))
	r.Header.Set("Origin", "https://attacker.test")
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("foreign origin allowed")
	}
	for _, raw := range []string{"", "https://user:pass@sentinel.test", "http://public.example.test"} {
		f.h.PublicURL = raw
		w := request(f.h, browser{}, "POST", "/api/portal/forgot-password", "", map[string]string{"email": f.owner.Email}, false)
		if w.Code != 503 {
			t.Fatal("unsafe reset origin accepted", raw, w.Code)
		}
	}
	f.h.PublicURL = "https://safe.example.test"
	f.e.senderPassword = ""
	if w := request(f.h, browser{}, "POST", "/api/portal/forgot-password", "", map[string]string{"email": f.owner.Email}, false); w.Code != 503 {
		t.Fatal("missing sender accepted")
	}
	f.e.senderPassword = "fake"
	var status int
	for i := 0; i < 20; i++ {
		status = request(f.h, browser{}, "POST", "/api/portal/forgot-password", "", map[string]string{"email": "unknown@example.test"}, false).Code
	}
	if status != 429 {
		t.Fatal("requests not rate limited", status)
	}
	// The schema remains available when opening a fresh account store without SMTP.
	s, err := Open(filepath.Join(t.TempDir(), "new.db"))
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
}

func TestPasswordRecoveryDeliveryRetriesOnlySafeTemporaryFailures(t *testing.T) {
	for _, uncertain := range []bool{false, true} {
		t.Run(map[bool]string{false: "temporary", true: "uncertain"}[uncertain], func(t *testing.T) {
			f := recoverySetup(t)
			requestRecovery(t, f)
			calls := 0
			f.e.Send = func(context.Context, EmailConfig, string, []string, []byte) error {
				calls++
				return &MailFailure{Category: "test failure", Temporary: true, Uncertain: uncertain}
			}
			if !f.e.deliverPasswordReset(context.Background()) {
				t.Fatal("mail not attempted")
			}
			if f.e.deliverPasswordReset(context.Background()) {
				t.Fatal("immediate retry")
			}
			f.now = f.now.Add(time.Minute)
			f.e.deliverPasswordReset(context.Background())
			if uncertain && calls != 1 {
				t.Fatal("uncertain mail retried")
			}
			if !uncertain && calls != 2 {
				t.Fatal("temporary failure did not retry")
			}
		})
	}
}
