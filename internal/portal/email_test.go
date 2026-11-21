package portal

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/mail"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"project-sentinel/internal/core"
	"project-sentinel/internal/httpapi"
	"project-sentinel/internal/store"
)

type emailTest struct {
	s       *Store
	h       *Server
	e       *EmailService
	owner   User
	ws      string
	changes *store.ChangeMemoryStore
	now     time.Time
	keyPath string
	c       savedEmail
}

func emailSetup(t *testing.T) *emailTest {
	t.Helper()
	s := openTest(t)
	owner := registerTest(t, s, "manager@example.test")
	ws := own(t, s, owner)
	f := &emailTest{s: s, owner: owner, ws: ws, now: time.Now().UTC(), changes: store.NewChangeMemoryStore(), keyPath: filepath.Join(t.TempDir(), "email.key")}
	s.now = func() time.Time { return f.now }
	f.h = New(s, "key", func(workspace string) (Backend, error) {
		api, err := httpapi.New(8080, time.Second, nil)
		if err != nil {
			return Backend{}, err
		}
		reader := Reader{Source: f.changes, Store: s, Workspace: workspace, IncludeHistory: true}
		api.RegisterReports(store.NewObservationMemoryStore(), store.NewBaselineMemoryStore(), reader, nil)
		api.RegisterDevices(store.NewObservationMemoryStore(), reader, nil)
		api.RegisterChanges(reader)
		return Backend{Handler: api.Handler(), Changes: f.changes}, nil
	}, http.NotFoundHandler())
	var err error
	f.e, err = OpenEmailService(f.h, f.keyPath)
	if err != nil {
		t.Fatal(err)
	}
	f.h.Email = f.e
	f.c = defaultEmail()
	f.c.Host = "smtp.example.test"
	f.c.Username = "sender@example.test"
	f.c.From = "sender@example.test"
	f.c.ReplyTo = "manager@example.test"
	f.c.ManagerName = "Clinic Manager"
	f.c.NetworkName = "Clinic"
	f.c.BaseURL = "https://portal.example.test"
	f.c.Alerts = []string{"manager@example.test"}
	f.c.Digests = []string{"manager@example.test"}
	f.c.Audits = []string{"it@example.test"}
	f.c.Immediate = true
	f.c.AuditEnabled = true
	f.c.Activated = f.now.Add(-time.Second).Unix()
	f.c.Cipher, err = f.e.seal(ws, "fake-app-password")
	if err != nil {
		t.Fatal(err)
	}
	if err = f.e.save(context.Background(), ws, f.c); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pair(context.Background(), ws); err != nil {
		t.Fatal(err)
	}
	f.fresh(t)
	return f
}
func (f *emailTest) fresh(t *testing.T) {
	t.Helper()
	state := CollectorStatus{LastContact: f.now, CaptureCheckedAt: f.now, CaptureHealthy: true, InitialComplete: true}
	raw, _ := json.Marshal(state)
	if _, err := f.s.db.Exec(`UPDATE portal_collectors SET status=? WHERE workspace=?`, string(raw), f.ws); err != nil {
		t.Fatal(err)
	}
}
func (f *emailTest) add(t *testing.T, id, summary string, risk core.RiskLevel) {
	t.Helper()
	v, err := core.NewBehavioralChange(id, "10.0.0.10", summary, risk, []core.Observation{{DeviceID: "10.0.0.10", Destination: "test.example", Protocol: "https", Bytes: 1000, Connections: 2, ObservedAt: f.now}}, f.now)
	if err != nil {
		t.Fatal(err)
	}
	v.NotificationStatus = core.NotificationDelivered
	if err = f.changes.Save(context.Background(), v); err != nil {
		t.Fatal(err)
	}
}
func emailText(t *testing.T, wire []byte) (*mail.Message, string, []byte) {
	t.Helper()
	message, err := mail.ReadMessage(bytes.NewReader(wire))
	if err != nil {
		t.Fatal(err)
	}
	_, params, err := mime.ParseMediaType(message.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	reader := multipart.NewReader(message.Body, params["boundary"])
	var text string
	var attachment []byte
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, part))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(part.Header.Get("Content-Type"), "text/plain") {
			text = string(data)
		} else {
			attachment = data
		}
	}
	return message, text, attachment
}
func TestEmailValidationSecretProtectionAndWorkspacePermissions(t *testing.T) {
	f := emailSetup(t)
	ctx := context.Background()
	if _, err := f.e.unseal("different-workspace", f.c.Cipher); err == nil {
		t.Fatal("credential not bound to workspace")
	}
	var raw string
	f.s.db.QueryRow(`SELECT value FROM portal_email_config WHERE workspace=?`, f.ws).Scan(&raw)
	if strings.Contains(raw, "fake-app-password") {
		t.Fatal("plaintext credential stored")
	}
	tech := registerTest(t, f.s, "tech@example.test")
	token, err := f.s.Invite(ctx, f.ws, tech.Email)
	if err != nil {
		t.Fatal(err)
	}
	if err = f.s.Accept(ctx, tech, token); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"settings", "history", "outcomes", "test", "audit"} {
		method := "GET"
		var body any
		if path == "test" || path == "audit" {
			method = "POST"
			body = map[string]string{"key": "test-request-123456"}
		}
		res := request(f.h, logged(t, f.s, tech), method, "/api/email/"+path, f.ws, body, true)
		if res.Code != 403 {
			t.Fatal(path, res.Code)
		}
	}
	res := request(f.h, logged(t, f.s, f.owner), "GET", "/api/email/settings", f.ws, nil, false)
	if res.Code != 200 || strings.Contains(res.Body.String(), f.c.Cipher) || strings.Contains(res.Body.String(), "fake-app-password") {
		t.Fatal("secret exposed", res.Code)
	}
	if res = request(f.h, logged(t, f.s, tech), "GET", "/api/email/settings", own(t, f.s, tech), nil, false); strings.Contains(res.Body.String(), "smtp.example.test") {
		t.Fatal("configuration leaked across workspaces")
	}
	for _, mutate := range []func(*EmailConfig){func(c *EmailConfig) { c.From = "attacker@example.test\r\nBcc: victim@example.test" }, func(c *EmailConfig) { c.Transport = "plain" }, func(c *EmailConfig) { c.BaseURL = "http://192.168.4.30:8083" }, func(c *EmailConfig) { c.Alerts = []string{"bad-address"} }, func(c *EmailConfig) { c.HourlyLimit = 0 }} {
		c := f.c.EmailConfig
		mutate(&c)
		if validateEmail(&c) == nil {
			t.Fatal("invalid config accepted")
		}
	}
}

func TestEmailFilteringRateLimitEscalationCooldownDigestAndWebhookIsolation(t *testing.T) {
	f := emailSetup(t)
	ctx := context.Background()
	f.c.HourlyLimit = 1
	f.e.save(ctx, f.ws, f.c)
	var wires [][]byte
	f.e.Send = func(_ context.Context, _ EmailConfig, _ string, _ []string, wire []byte) error {
		wires = append(wires, append([]byte(nil), wire...))
		return nil
	}
	f.add(t, "medium", "Routine novelty", core.RiskMedium)
	f.e.Tick(ctx)
	f.add(t, "high", "Unusual upload", core.RiskHigh)
	f.e.Tick(ctx)
	f.add(t, "deferred", "Other upload", core.RiskHigh)
	f.e.Tick(ctx)
	if len(wires) != 1 {
		t.Fatalf("rate limit/threshold failed: %d", len(wires))
	}
	message, text, _ := emailText(t, wires[0])
	if message.Header.Get("Reply-To") != "\"Clinic Manager\" <manager@example.test>" || !strings.Contains(text, "workspace="+f.ws) || !strings.Contains(text, "finding=high") {
		t.Fatal("email routing or scoped link wrong", message.Header, text)
	}
	var outcome string
	f.s.db.QueryRow(`SELECT outcome FROM portal_email_seen WHERE workspace=? AND finding='deferred'`, f.ws).Scan(&outcome)
	if outcome != "deferred" {
		t.Fatal(outcome)
	}
	f.now = f.now.Add(61 * time.Minute)
	f.fresh(t)
	f.add(t, "medium", "Routine novelty", core.RiskCritical)
	f.e.Tick(ctx)
	if len(wires) != 2 {
		t.Fatal("meaningful escalation did not qualify")
	}
	f.c.HourlyLimit = 10
	f.e.save(ctx, f.ws, f.c)
	f.add(t, "repeated", "Routine novelty", core.RiskCritical)
	f.e.Tick(ctx)
	f.s.db.QueryRow(`SELECT outcome FROM portal_email_seen WHERE workspace=? AND finding='repeated'`, f.ws).Scan(&outcome)
	if outcome != "suppressed_cooldown" {
		t.Fatal("cooldown did not suppress equivalent event", outcome)
	}
	f.c.DigestSchedule = "daily"
	f.c.NextDigest = f.now.Unix()
	f.e.save(ctx, f.ws, f.c)
	f.e.Tick(ctx)
	_, text, _ = emailText(t, wires[len(wires)-1])
	if !strings.Contains(text, "NEW") || !strings.Contains(text, "deferred") || !strings.Contains(text, "10.0.0.10 / high / detected") {
		t.Fatal("digest omitted grouped or deferred findings", text)
	}
	v, _ := f.changes.Get(ctx, "high")
	if v.NotificationStatus != core.NotificationDelivered || v.Risk != core.RiskHigh {
		t.Fatal("email changed detector/webhook state")
	}
	c, _ := f.e.load(ctx, f.ws)
	if c.NextDigest <= f.now.Unix() {
		t.Fatal("digest schedule not advanced")
	}
}

func TestEmailDurableRetriesStableMessageAndUncertainRestart(t *testing.T) {
	f := emailSetup(t)
	ctx := context.Background()
	f.c.Immediate = false
	f.e.save(ctx, f.ws, f.c)
	id, err := f.e.queue(ctx, f.ws, f.c, "test", "", "same-request", "Test", "Body", []string{f.c.ReplyTo}, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.e.queue(ctx, f.ws, f.c, "test", "", "same-request", "Test", "Changed", []string{f.c.ReplyTo}, nil)
	if err != nil || second != id {
		t.Fatal("request not idempotent")
	}
	var first []byte
	f.e.Send = func(_ context.Context, _ EmailConfig, _ string, _ []string, wire []byte) error {
		first = append([]byte(nil), wire...)
		return &MailFailure{Category: "SMTP recipient rejected (code 450)", Temporary: true}
	}
	f.e.Tick(ctx)
	history, _ := f.e.deliveries(ctx, f.ws)
	if history[0].State != "retry" || history[0].Attempts != 1 {
		t.Fatal(history)
	}
	restarted, err := OpenEmailService(f.h, f.keyPath)
	if err != nil {
		t.Fatal(err)
	}
	restarted.Send = func(_ context.Context, _ EmailConfig, password string, _ []string, wire []byte) error {
		if password != "fake-app-password" || !bytes.Equal(wire, first) {
			t.Fatal("restart changed MIME snapshot or credential")
		}
		return nil
	}
	f.now = f.now.Add(time.Minute)
	restarted.Tick(ctx)
	history, _ = restarted.deliveries(ctx, f.ws)
	if history[0].State != "accepted" || history[0].Attempts != 2 {
		t.Fatal(history)
	}
	_, err = f.s.db.Exec(`UPDATE portal_email_deliveries SET state='sending' WHERE id=?`, id)
	if err != nil {
		t.Fatal(err)
	}
	restarted, err = OpenEmailService(f.h, f.keyPath)
	if err != nil {
		t.Fatal(err)
	}
	restarted.Send = func(context.Context, EmailConfig, string, []string, []byte) error {
		t.Fatal("uncertain submission automatically repeated")
		return nil
	}
	restarted.Tick(ctx)
	history, _ = restarted.deliveries(ctx, f.ws)
	if history[0].State != "uncertain" {
		t.Fatal(history)
	}
}

func TestManualAuditSnapshotAndIndependentSchedule(t *testing.T) {
	f := emailSetup(t)
	ctx := context.Background()
	f.add(t, "finding", "Investigate destination", core.RiskHigh)
	if err := f.s.Append(ctx, f.ws, "finding", f.owner, "Question for IT: is this a backup?", ""); err != nil {
		t.Fatal(err)
	}
	f.c.AuditSchedule = "weekly"
	f.c.NextAudit = f.now.Add(48 * time.Hour).Unix()
	f.c.Immediate = false
	f.e.save(ctx, f.ws, f.c)
	by := logged(t, f.s, f.owner)
	data := map[string]any{"key": "audit-request-123456", "recipient": "it@example.test", "start": f.now.Add(-24 * time.Hour), "end": f.now.Add(time.Minute), "message": "Please review the saved finding"}
	res := request(f.h, by, "POST", "/api/email/audit", f.ws, data, true)
	if res.Code != 202 {
		t.Fatal(res.Code, res.Body.String())
	}
	var wire []byte
	f.e.Send = func(_ context.Context, _ EmailConfig, _ string, to []string, w []byte) error {
		if len(to) != 1 || to[0] != "it@example.test" {
			t.Fatal(to)
		}
		wire = append([]byte(nil), w...)
		return nil
	}
	f.e.Tick(ctx)
	message, text, attachment := emailText(t, wire)
	if !strings.Contains(message.Header.Get("From"), "sender@example.test") || !strings.Contains(message.Header.Get("Reply-To"), "manager@example.test") || !strings.Contains(text, "manager@example.test") || !strings.Contains(string(attachment), "Question for IT") {
		t.Fatal("audit identity, handoff or attributed comments missing", text, string(attachment))
	}
	before := append([]byte(nil), wire...)
	f.s.Append(ctx, f.ws, "finding", f.owner, "Later conclusion", string(core.StatusExplained))
	var saved []byte
	f.s.db.QueryRow(`SELECT wire FROM portal_email_deliveries WHERE workspace=? AND kind='audit'`, f.ws).Scan(&saved)
	if !bytes.Equal(before, saved) {
		t.Fatal("attachment changed after later comments")
	}
	c, _ := f.e.load(ctx, f.ws)
	if c.NextAudit != f.c.NextAudit {
		t.Fatal("manual send changed recurring schedule")
	}
	data["recipient"] = "unconfigured@example.test"
	data["key"] = "different-request-123456"
	res = request(f.h, by, "POST", "/api/email/audit", f.ws, data, true)
	if res.Code != 400 {
		t.Fatal("unconfigured recipient accepted")
	}
}

func TestMailSchedulesAndFailureClassification(t *testing.T) {
	now := time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC)
	if nextMail(now, "off", 9, 1) != 0 || time.Unix(nextMail(now, "daily", 9, 1), 0).UTC().Day() != 20 || time.Unix(nextMail(now, "weekly", 9, 1), 0).UTC().Weekday() != time.Monday {
		t.Fatal("UTC schedule calculation incorrect")
	}
	for _, failure := range []*MailFailure{{Category: "Authentication rejected"}, {Category: "Timeout after DATA", Uncertain: true}} {
		f := emailSetup(t)
		ctx := context.Background()
		f.c.Immediate = false
		f.e.save(ctx, f.ws, f.c)
		f.e.queue(ctx, f.ws, f.c, "test", "", "failure", "Test", "Body", []string{f.c.ReplyTo}, nil)
		f.e.Send = func(context.Context, EmailConfig, string, []string, []byte) error { return failure }
		f.e.Tick(ctx)
		h, _ := f.e.deliveries(ctx, f.ws)
		want := "failed"
		if failure.Uncertain {
			want = "uncertain"
		}
		if h[0].State != want {
			t.Fatal(h)
		}
	}
}

func TestDigestRetryDoesNotMarkLaterFindingsAsPreviouslyReported(t *testing.T) {
	f := emailSetup(t)
	ctx := context.Background()
	id, err := f.e.queue(ctx, f.ws, f.c, "digest", "", "digest-slot", "Digest", "Original snapshot", f.c.Digests, nil, []string{"original"})
	if err != nil {
		t.Fatal(err)
	}
	again, err := f.e.queue(ctx, f.ws, f.c, "digest", "", "digest-slot", "Digest", "Later snapshot", f.c.Digests, nil, []string{"later"})
	if err != nil || again != id {
		t.Fatal("digest retry not idempotent", err)
	}
	var count int
	if err = f.s.db.QueryRow(`SELECT count(*) FROM portal_email_digest_items WHERE delivery=? AND finding='later'`, id).Scan(&count); err != nil || count != 0 {
		t.Fatal("later finding falsely marked as included in old snapshot", count, err)
	}
}

func TestResetEmailSettingsIsConfirmedScopedAndCancelsPendingMail(t *testing.T) {
	f := emailSetup(t)
	ctx := context.Background()
	id, err := f.e.queue(ctx, f.ws, f.c, "test", "", "reset-email-test", "Test", "body", f.c.Alerts, nil)
	if err != nil {
		t.Fatal(err)
	}
	other := registerTest(t, f.s, "other@example.test")
	otherWS := own(t, f.s, other)
	if err := f.e.save(ctx, otherWS, f.c); err != nil {
		t.Fatal(err)
	}
	b := logged(t, f.s, f.owner)
	res := request(f.h, b, "POST", "/api/email/settings/reset", f.ws, map[string]string{"confirmation": "wrong"}, true)
	if res.Code != 400 {
		t.Fatal("missing confirmation accepted", res.Code)
	}
	res = request(f.h, b, "POST", "/api/email/settings/reset", f.ws, map[string]string{"confirmation": "RESET EMAIL SETTINGS"}, false)
	if res.Code != 403 {
		t.Fatal("missing CSRF accepted", res.Code)
	}
	res = request(f.h, b, "POST", "/api/email/settings/reset", f.ws, map[string]string{"confirmation": "RESET EMAIL SETTINGS"}, true)
	if res.Code != 200 {
		t.Fatal(res.Code, res.Body.String())
	}
	cleared, err := f.e.load(ctx, f.ws)
	if err != nil || cleared.From != "" || cleared.Cipher != "" || cleared.Immediate || cleared.AuditEnabled {
		t.Fatal("email configuration retained", err)
	}
	retained, err := f.e.load(ctx, otherWS)
	if err != nil || retained.From != f.c.From {
		t.Fatal("other workspace changed", err)
	}
	var state string
	if err = f.s.db.QueryRow(`SELECT state FROM portal_email_deliveries WHERE id=?`, id).Scan(&state); err != nil || state != "cancelled" {
		t.Fatal("queued mail survived reset", state, err)
	}
}

func TestLocalEmailLinksFollowCurrentPortalLANAddress(t *testing.T) {
	f := emailSetup(t)
	ctx := context.Background()
	f.h.PublicURL = "https://192.168.4.25:8443"
	f.c.BaseURL = "https://192.168.4.30:8443"
	if err := f.e.save(ctx, f.ws, f.c); err != nil {
		t.Fatal(err)
	}
	c, err := f.e.load(ctx, f.ws)
	if err != nil || c.BaseURL != f.h.PublicURL {
		t.Fatal("email links retained a stale LAN IP", err)
	}
	f.c.BaseURL = "https://portal.example.test"
	if err := f.e.save(ctx, f.ws, f.c); err != nil {
		t.Fatal(err)
	}
	c, err = f.e.load(ctx, f.ws)
	if err != nil || c.BaseURL != f.c.BaseURL {
		t.Fatal("explicit public proxy URL overwritten", err)
	}
}

func TestAuditOptionalInvitationIsScopedAndRevocable(t *testing.T) {
	f := emailSetup(t)
	ctx := context.Background()
	token, err := f.s.Invite(ctx, f.ws, "tech@clinic.test")
	if err != nil {
		t.Fatal(err)
	}
	send := func(key, invitation string) (string, error) {
		return f.e.audit(ctx, f.ws, f.c, f.now.Add(-time.Hour), f.now.Add(time.Minute), "it@example.test", "Manager", "Please investigate", key, invitation)
	}
	id, err := send("audit-no-invite", "")
	if err != nil {
		t.Fatal(err)
	}
	var wire []byte
	if err = f.s.db.QueryRow(`SELECT wire FROM portal_email_deliveries WHERE id=?`, id).Scan(&wire); err != nil {
		t.Fatal(err)
	}
	_, text, _ := emailText(t, wire)
	if strings.Contains(text, "?workspace=") || strings.Contains(text, "?invite=") || !strings.Contains(text, "No workspace invitation is included") {
		t.Fatal("report includes misleading access link")
	}
	for _, bad := range []string{"https://portal.example.test/?workspace=" + f.ws, strings.Repeat("z", 32)} {
		if _, err = send("invalid-invitation", bad); err == nil {
			t.Fatal("invalid invitation accepted")
		}
	}
	other := "another-workspace"
	otherToken, err := f.s.Invite(ctx, other, "tech@clinic.test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = send("cross-workspace", otherToken); err == nil {
		t.Fatal("cross-workspace invitation accepted")
	}
	id, err = send("report-with-invite", "https://portal.example.test/?invite="+token)
	if err != nil {
		t.Fatal(err)
	}
	if err = f.s.db.QueryRow(`SELECT wire FROM portal_email_deliveries WHERE id=?`, id).Scan(&wire); err != nil {
		t.Fatal(err)
	}
	_, text, _ = emailText(t, wire)
	if !strings.Contains(text, "?invite="+token) || !strings.Contains(text, "tech@clinic.test") || !strings.Contains(text, "Accept invitation") || strings.Contains(text, "?workspace=") {
		t.Fatal("invitation missing or misleading")
	}
	// Sending the attachment alone never grants workspace membership.

	if _, err = f.s.db.Exec(`UPDATE portal_invites SET used=1 WHERE token=?`, hash(token)); err != nil {
		t.Fatal(err)
	}
	if _, err = send("used-invitation", token); err == nil {
		t.Fatal("used invitation accepted")
	}
	f.e.Send = func(context.Context, EmailConfig, string, []string, []byte) error { return nil }
	f.e.deliver(ctx) // The report without an invitation is still deliverable.
	f.e.deliver(ctx)
	var state string
	if err = f.s.db.QueryRow(`SELECT state FROM portal_email_deliveries WHERE id=?`, id).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "cancelled" {
		t.Fatal("stale invitation was sent", state)
	}
}
