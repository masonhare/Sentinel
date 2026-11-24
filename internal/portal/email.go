package portal

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"project-sentinel/internal/cleanup"
	"sort"
	"strings"
	"sync"
	"time"
)

// EmailConfig contains workspace SMTP, recipient and schedule settings.
type EmailConfig struct {
	Host            string   `json:"host"`
	Port            int      `json:"port"`
	Transport       string   `json:"transport"`
	Username        string   `json:"username"`
	From            string   `json:"from"`
	SenderName      string   `json:"senderName"`
	ManagerName     string   `json:"managerName"`
	ReplyTo         string   `json:"replyTo"`
	NetworkName     string   `json:"networkName"`
	BaseURL         string   `json:"baseURL"`
	Alerts          []string `json:"alerts"`
	Digests         []string `json:"digests"`
	Audits          []string `json:"audits"`
	Immediate       bool     `json:"immediate"`
	AuditEnabled    bool     `json:"auditEnabled"`
	Minimum         string   `json:"minimum"`
	CooldownMinutes int      `json:"cooldownMinutes"`
	HourlyLimit     int      `json:"hourlyLimit"`
	DigestSchedule  string   `json:"digestSchedule"`
	AuditSchedule   string   `json:"auditSchedule"`
	HourUTC         int      `json:"hourUTC"`
	WeekdayUTC      int      `json:"weekdayUTC"`
	AuditHours      int      `json:"auditHours"`
}
type savedEmail struct {
	ScheduleError string `json:"scheduleError,omitempty"`
	InviteHash    string `json:"inviteHash,omitempty"`
	InviteEmail   string `json:"inviteEmail,omitempty"`
	createInvite  bool
	EmailConfig
	Cipher     string `json:"secret,omitempty"`
	Activated  int64  `json:"activated"`
	NextDigest int64  `json:"nextDigest"`
	NextAudit  int64  `json:"nextAudit"`
}

// EmailDelivery records an individual persisted email delivery attempt.
type EmailDelivery struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	Finding    string   `json:"finding"`
	State      string   `json:"state"`
	Recipients []string `json:"recipients"`
	Subject    string   `json:"subject"`
	Created    int64    `json:"created"`
	Attempts   int      `json:"attempts"`
	Error      string   `json:"error"`
}

// EmailService manages workspace email configuration and the durable outbox.
type EmailService struct {
	server         *Server
	key            []byte
	mu             sync.Mutex
	managed        bool
	senderAddress  string
	senderPassword string
	demoMailDir    string
	Send           func(context.Context, EmailConfig, string, []string, []byte) error
}

// OpenEmailService opens the durable email outbox and workspace secret encryption.
func OpenEmailService(s *Server, keyPath string) (*EmailService, error) {
	key, err := os.ReadFile(keyPath)
	if errors.Is(err, os.ErrNotExist) {
		key = make([]byte, 32)
		if _, err = rand.Read(key); err != nil {
			return nil, err
		}
		f, e := os.OpenFile(keyPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return nil, e
		}
		_, err = f.Write(key)
		err = errors.Join(err, f.Close())
		if err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	if len(key) != 32 {
		return nil, errors.New("invalid email encryption key; restore the portal email key backup")
	}
	service := &EmailService{server: s, key: key, Send: SMTPTransmit}
	if s.demoEmail() {
		service.demoMailDir = filepath.Join(filepath.Dir(keyPath), "demo-mail")
	}
	_, err = s.Store.db.Exec(`CREATE TABLE IF NOT EXISTS portal_email_config(workspace TEXT PRIMARY KEY,value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS portal_email_deliveries(id TEXT PRIMARY KEY,workspace TEXT NOT NULL,dedup TEXT NOT NULL,kind TEXT NOT NULL,finding TEXT NOT NULL,state TEXT NOT NULL,recipients TEXT NOT NULL,subject TEXT NOT NULL,wire BLOB NOT NULL,settings TEXT NOT NULL,created INTEGER NOT NULL,attempts INTEGER NOT NULL DEFAULT 0,due INTEGER NOT NULL,error TEXT NOT NULL DEFAULT '',UNIQUE(workspace,dedup));
CREATE INDEX IF NOT EXISTS portal_email_due ON portal_email_deliveries(state,due);
CREATE TABLE IF NOT EXISTS portal_email_seen(workspace TEXT NOT NULL,finding TEXT NOT NULL,risk TEXT NOT NULL,outcome TEXT NOT NULL,reason TEXT NOT NULL,at INTEGER NOT NULL,PRIMARY KEY(workspace,finding));
CREATE TABLE IF NOT EXISTS portal_email_digest_items(delivery TEXT NOT NULL,finding TEXT NOT NULL,PRIMARY KEY(delivery,finding));
UPDATE portal_email_deliveries SET state='uncertain',error='Portal stopped during SMTP submission; inspect the mailbox before manually retrying' WHERE state='sending';`)
	return service, err
}
func (e *EmailService) seal(ws, secret string) (string, error) {
	block, err := aes.NewCipher(e.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(secret), []byte(ws))), nil
}
func (e *EmailService) unseal(ws, encrypted string) (string, error) {
	if encrypted == "" {
		return "", nil
	}
	data, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(e.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(data) < gcm.NonceSize() {
		return "", errors.New("invalid saved email credential")
	}
	raw, err := gcm.Open(nil, data[:gcm.NonceSize()], data[gcm.NonceSize():], []byte(ws))
	return string(raw), err
}
func defaultEmail() savedEmail {
	return savedEmail{EmailConfig: EmailConfig{Port: 587, Transport: "starttls", SenderName: "Sentinel", Minimum: "high", CooldownMinutes: 60, HourlyLimit: 10, DigestSchedule: "off", AuditSchedule: "off", HourUTC: 9, WeekdayUTC: 1, AuditHours: 24}}
}
func (e *EmailService) load(ctx context.Context, ws string) (c savedEmail, loadErr error) {
	c = defaultEmail()
	defer e.applySender(&c)
	c.BaseURL = e.server.PublicURL
	var raw string
	err := e.server.Store.db.QueryRowContext(ctx, `SELECT value FROM portal_email_config WHERE workspace=?`, ws).Scan(&raw)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return c, nil
		}
		return c, err
	}
	err = json.Unmarshal([]byte(raw), &c)
	// Local-IP links follow the active LAN listener after DHCP changes. Preserve
	// deliberately configured public DNS/proxy URLs.
	if e.server.PublicURL != "" {
		u, parseErr := url.Parse(c.BaseURL)
		if parseErr == nil {
			ip := net.ParseIP(u.Hostname())
			if c.BaseURL == "" || u.Hostname() == "localhost" || (ip != nil && (ip.IsPrivate() || ip.IsLoopback())) {
				c.BaseURL = e.server.PublicURL
			}
		}
	}
	return c, err
}
func rank(r string) int { return map[string]int{"low": 1, "medium": 2, "high": 3, "critical": 4}[r] }
func validateEmail(c *EmailConfig) error {
	for _, s := range []string{c.Host, c.Username, c.SenderName, c.ManagerName, c.NetworkName, c.BaseURL} {
		if strings.ContainsAny(s, "\r\n\x00") || len(s) > 500 {
			return errors.New("email settings contain invalid characters or exceed limits")
		}
	}
	if c.Host == "" || strings.ContainsAny(c.Host, "/:@ ") || c.Port < 1 || c.Port > 65535 || (c.Transport != "tls" && c.Transport != "starttls") {
		return errors.New("SMTP host, valid port and TLS or STARTTLS are required")
	}
	var err error
	c.From, err = email(c.From)
	if err != nil {
		return err
	}
	c.ReplyTo, err = email(c.ReplyTo)
	if err != nil {
		return err
	}
	if c.NetworkName == "" || c.ManagerName == "" {
		return errors.New("network and requesting manager names are required")
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return errors.New("use a recipient-reachable portal origin URL without credentials, query or path")
	}
	ip := net.ParseIP(u.Hostname())
	loop := u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())
	if u.Scheme != "https" && !(u.Scheme == "http" && loop) {
		return errors.New("portal email links require HTTPS except for local-only loopback tests")
	}
	c.BaseURL = strings.TrimRight(c.BaseURL, "/")
	for _, list := range []*[]string{&c.Alerts, &c.Digests, &c.Audits} {
		if len(*list) > 10 {
			return errors.New("at most ten recipients per channel")
		}
		seen := map[string]bool{}
		result := []string{}
		for _, v := range *list {
			v, err = email(v)
			if err != nil {
				return err
			}
			if !seen[v] {
				result = append(result, v)
				seen[v] = true
			}
		}
		*list = result
	}
	validSchedule := func(v string) bool { return v == "off" || v == "daily" || v == "weekly" }
	if !validSchedule(c.DigestSchedule) || !validSchedule(c.AuditSchedule) || c.HourUTC < 0 || c.HourUTC > 23 || c.WeekdayUTC < 0 || c.WeekdayUTC > 6 || c.AuditHours < 1 || c.AuditHours > 8784 || rank(c.Minimum) == 0 || c.CooldownMinutes < 1 || c.CooldownMinutes > 10080 || c.HourlyLimit < 1 || c.HourlyLimit > 100 {
		return errors.New("invalid severity, cooldown, hourly limit, report period or UTC schedule")
	}
	if c.Immediate && len(c.Alerts) == 0 || c.DigestSchedule != "off" && len(c.Digests) == 0 || c.AuditEnabled && len(c.Audits) == 0 || !c.AuditEnabled && c.AuditSchedule != "off" {
		return errors.New("enabled email channels need explicit recipients; scheduled audits require audit delivery enabled")
	}
	return nil
}
func nextMail(now time.Time, schedule string, hour, weekday int) int64 {
	if schedule == "off" {
		return 0
	}
	now = now.UTC()
	next := time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, time.UTC)
	if schedule == "weekly" {
		next = next.AddDate(0, 0, (weekday-int(next.Weekday())+7)%7)
		if !next.After(now) {
			next = next.AddDate(0, 0, 7)
		}
	} else if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	return next.Unix()
}
func (e *EmailService) save(ctx context.Context, ws string, c savedEmail) error {
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	_, err = e.server.Store.db.ExecContext(ctx, `INSERT INTO portal_email_config(workspace,value) VALUES(?,?) ON CONFLICT(workspace) DO UPDATE SET value=excluded.value`, ws, string(raw))
	return err
}

// Queue stores the immutable MIME snapshot and SMTP settings before any external send.
func (e *EmailService) queue(ctx context.Context, ws string, c savedEmail, kind, finding, dedup, subject, text string, to []string, attachment []byte, digestItems ...[]string) (string, error) {
	if e.managed && !e.SenderReady() {
		return "", errors.New("Sentinel email delivery is not configured; contact the service operator")
	}
	e.applySender(&c)
	if len(to) == 0 {
		return "", errors.New("no recipients configured")
	}
	var existing string
	if err := e.server.Store.db.QueryRowContext(ctx, `SELECT id FROM portal_email_deliveries WHERE workspace=? AND dedup=?`, ws, dedup).Scan(&existing); err == nil {
		return existing, nil
	}
	var queued int
	var size int64
	if err := e.server.Store.db.QueryRowContext(ctx, `SELECT count(*),coalesce(sum(length(wire)),0) FROM portal_email_deliveries WHERE state IN ('queued','retry','sending')`).Scan(&queued, &size); err != nil {
		return "", err
	}
	if queued >= 200 || size > 64<<20 || len(attachment) > 4<<20 {
		return "", errors.New("email queue or audit size limit reached; inspect delivery history")
	}
	id := secret()
	now := e.server.Store.now().UTC()
	wire, err := mailWire(c.EmailConfig, id, subject, to, text, attachment, now)
	if err != nil {
		return "", err
	}
	if len(wire) > 6<<20 {
		return "", errors.New("email exceeds six MiB limit")
	}
	if size+int64(len(wire)) > 64<<20 {
		return "", errors.New("email queue size limit reached")
	}
	settings, _ := json.Marshal(c)
	recipients, _ := json.Marshal(to)
	tx, err := e.server.Store.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer cleanup.Rollback(tx)
	if c.createInvite {
		if _, err = tx.ExecContext(ctx, `INSERT INTO portal_invites(token,workspace,email,expires) VALUES(?,?,'',?)`, c.InviteHash, ws, now.Add(48*time.Hour).Unix()); err != nil {
			return "", err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO portal_email_deliveries(id,workspace,dedup,kind,finding,state,recipients,subject,wire,settings,created,due) VALUES(?,?,?,?,?,'queued',?,?,?,?,?,?)`, id, ws, dedup, kind, finding, string(recipients), subject, wire, string(settings), now.Unix(), now.Unix())
	if err != nil {
		return "", err
	}
	for _, items := range digestItems {
		for _, findingID := range items {
			if _, err = tx.ExecContext(ctx, `INSERT INTO portal_email_digest_items(delivery,finding) VALUES(?,?)`, id, findingID); err != nil {
				return "", err
			}
		}
	}
	return id, tx.Commit()
}
func (e *EmailService) deliveries(ctx context.Context, ws string) ([]EmailDelivery, error) {
	rows, err := e.server.Store.db.QueryContext(ctx, `SELECT id,kind,finding,state,recipients,subject,created,attempts,error FROM portal_email_deliveries WHERE workspace=? ORDER BY created DESC,rowid DESC LIMIT 100`, ws)
	if err != nil {
		return nil, err
	}
	defer cleanup.Close(rows)
	result := []EmailDelivery{}
	for rows.Next() {
		var v EmailDelivery
		var raw string
		if err = rows.Scan(&v.ID, &v.Kind, &v.Finding, &v.State, &raw, &v.Subject, &v.Created, &v.Attempts, &v.Error); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(raw), &v.Recipients)
		result = append(result, v)
	}
	return result, rows.Err()
}
func (e *EmailService) audit(ctx context.Context, ws string, c savedEmail, start, end time.Time, recipient, by, message, key string, invitation ...string) (string, error) {
	if !c.AuditEnabled {
		return "", errors.New("enable audit delivery in email settings first")
	}
	found := false
	for _, v := range c.Audits {
		if v == recipient {
			found = true
		}
	}
	if !found {
		return "", errors.New("select an explicitly configured audit recipient")
	}
	b, err := e.server.backend(ws)
	if err != nil {
		return "", err
	}
	e.server.evidenceMu.RLock()
	defer e.server.evidenceMu.RUnlock()
	query := url.Values{"format": {"html"}, "start": {start.UTC().Format(time.RFC3339Nano)}, "end": {end.UTC().Format(time.RFC3339Nano)}, "findings": {"all"}}
	r := httptest.NewRequest("GET", "http://portal.internal/api/reports/summary?"+query.Encode(), nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	b.Handler.ServeHTTP(rec, r)
	if rec.Code != 200 {
		return "", errors.New("audit report could not be generated; check report dates")
	}
	access := "No workspace invitation is included. You can review the attachment and reply to the manager."
	if len(invitation) > 0 && strings.TrimSpace(invitation[0]) != "" {
		token := strings.TrimSpace(invitation[0])
		var account string
		var expires int64
		if token != "create" {
			if u, parseErr := url.Parse(token); parseErr == nil && u.IsAbs() {
				token = u.Query().Get("invite")
			}
			if len(token) < 20 || len(token) > 100 {
				return "", errors.New("use a private invitation link from Workspace access, not a workspace link")
			}
			err = e.server.Store.db.QueryRowContext(ctx, `SELECT email,expires FROM portal_invites WHERE token=? AND workspace=? AND used=0 AND expires>?`, hash(token), ws, e.server.Store.now().Unix()).Scan(&account, &expires)
			if err != nil {
				return "", errors.New("invitation must be active and belong to this workspace")
			}
		} else {
			token = secret()
			expires = e.server.Store.now().Add(48 * time.Hour).Unix()
			c.createInvite = true
		}
		c.InviteHash, c.InviteEmail = hash(token), account

		access = fmt.Sprintf("Accept invitation to investigate %s: %s/?invite=%s\nSign in or create an account using exactly %s. Investigator access is granted after acceptance. This invitation expires %s. After accepting, select this workspace in Sentinel.", c.NetworkName, c.BaseURL, url.QueryEscape(token), account, time.Unix(expires, 0).UTC().Format(time.RFC3339))
		if account == "" {
			access = fmt.Sprintf("Accept invitation to investigate %s: %s/?invite=%s\nThis private link can be accepted once by a signed-in user, or used to create an account. Share only with your intended investigator. Expires %s.", c.NetworkName, c.BaseURL, url.QueryEscape(token), time.Unix(expires, 0).UTC().Format(time.RFC3339))
		}
	}
	text := fmt.Sprintf("Sentinel audit report for %s\nRequested by: %s\nReply to: %s\nReport period: %s to %s\n\n%s\n\n%s\n\nThe HTML attachment is a saved report. Download it and open it in a browser if your email preview shows code. Reply in your email client to contact the manager; replies are not imported into Sentinel.", c.NetworkName, by, c.ReplyTo, start.UTC().Format(time.RFC3339), end.UTC().Format(time.RFC3339), message, access)
	return e.queue(ctx, ws, c, "audit", "", key, "Sentinel audit report - "+c.NetworkName, text, []string{recipient}, rec.Body.Bytes())
}

func (e *EmailService) handle(w http.ResponseWriter, r *http.Request, ws, role string, u User) bool {
	if !strings.HasPrefix(r.URL.Path, "/api/email/") {
		return false
	}
	if role != "owner" {
		failure(w, 403, "Only the workspace owner can configure or send email and inspect delivery history")
		return true
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	c, err := e.load(r.Context(), ws)
	if err != nil {
		failure(w, 503, "Email configuration unavailable")
		return true
	}
	switch {
	case r.URL.Path == "/api/email/preview" && r.Method == "GET":
		e.demoPreview(w, r, ws)
	case r.URL.Path == "/api/email/settings/reset" && r.Method == "POST":
		var req struct {
			Confirmation string `json:"confirmation"`
		}
		if !body(w, r, &req) {
			return true
		}
		if req.Confirmation != "RESET EMAIL SETTINGS" {
			failure(w, 400, "Confirm resetting this workspace's email settings")
			return true
		}
		tx, resetErr := e.server.Store.db.BeginTx(r.Context(), nil)
		if resetErr == nil {
			defer cleanup.Rollback(tx)
			_, resetErr = tx.ExecContext(r.Context(), `DELETE FROM portal_email_config WHERE workspace=?`, ws)
			if resetErr == nil {
				_, resetErr = tx.ExecContext(r.Context(), `UPDATE portal_email_deliveries SET state='cancelled',error='Email settings reset by workspace owner',wire=X'',settings='{}' WHERE workspace=? AND state IN ('queued','retry')`, ws)
			}
			if resetErr == nil {
				resetErr = tx.Commit()
			}
		}
		if resetErr != nil {
			failure(w, 503, "Could not reset email settings")
		} else {
			jsonReply(w, 200, map[string]bool{"reset": true})
		}
	case r.URL.Path == "/api/email/settings" && r.Method == "GET":
		public := c.EmailConfig
		if e.managed {
			public.Host = ""
			public.Port = 0
			public.Transport = ""
			public.Username = ""
		}
		jsonReply(w, 200, map[string]any{"config": public, "passwordSet": c.Cipher != "", "senderManaged": e.managed, "senderReady": e.SenderReady(), "demoMail": e.server.demoEmail(), "nextDigest": c.NextDigest, "nextAudit": c.NextAudit, "activated": c.Activated, "scheduleError": c.ScheduleError})
	case r.URL.Path == "/api/email/settings" && r.Method == "POST":
		var req struct {
			Config        EmailConfig `json:"config"`
			Password      string      `json:"password"`
			ClearPassword bool        `json:"clearPassword"`
		}
		if !body(w, r, &req) {
			return true
		}
		if e.managed {
			if req.Password != "" || req.ClearPassword ||
				(req.Config.From != "" && req.Config.From != c.From) ||
				(req.Config.Host != "" && req.Config.Host != c.Host) ||
				(req.Config.Username != "" && req.Config.Username != c.Username) ||
				(req.Config.Port != 0 && req.Config.Port != c.Port) ||
				(req.Config.Transport != "" && req.Config.Transport != c.Transport) ||
				(req.Config.SenderName != "" && req.Config.SenderName != c.SenderName) {
				failure(w, 403, "The Sentinel sender is managed by the service operator")
				return true
			}
			effective := savedEmail{EmailConfig: req.Config}
			e.applySender(&effective)
			req.Config = effective.EmailConfig
		}
		if len(req.Password) > 1024 {
			failure(w, 400, "SMTP credential exceeds limit")
			return true
		}
		if err = validateEmail(&req.Config); err != nil {
			failure(w, 400, err.Error())
			return true
		}
		old := c
		c.ScheduleError = ""
		c.EmailConfig = req.Config
		if req.ClearPassword {
			c.Cipher = ""
		}
		if req.Password != "" {
			c.Cipher, err = e.seal(ws, req.Password)
			if err != nil {
				failure(w, 503, "Could not protect SMTP credential")
				return true
			}
		}
		if !e.managed && c.Username != "" && c.Cipher == "" {
			failure(w, 400, "SMTP username requires a saved password or app password")
			return true
		}
		if c.Username == "" {
			c.Cipher = ""
		}
		now := e.server.Store.now()
		if c.Activated == 0 {
			c.Activated = now.Unix()
		}
		if old.DigestSchedule != c.DigestSchedule || old.HourUTC != c.HourUTC || old.WeekdayUTC != c.WeekdayUTC {
			c.NextDigest = nextMail(now, c.DigestSchedule, c.HourUTC, c.WeekdayUTC)
		}
		if old.AuditSchedule != c.AuditSchedule || old.HourUTC != c.HourUTC || old.WeekdayUTC != c.WeekdayUTC {
			c.NextAudit = nextMail(now, c.AuditSchedule, c.HourUTC, c.WeekdayUTC)
		}
		if err = e.save(r.Context(), ws, c); err != nil {
			failure(w, 503, "Could not save email settings")
		} else {
			jsonReply(w, 200, map[string]bool{"saved": true})
		}
	case r.URL.Path == "/api/email/history" && r.Method == "GET":
		v, err := e.deliveries(r.Context(), ws)
		if err != nil {
			failure(w, 503, "Delivery history unavailable")
		} else {
			jsonReply(w, 200, v)
		}
	case r.URL.Path == "/api/email/outcomes" && r.Method == "GET":
		rows, err := e.server.Store.db.QueryContext(r.Context(), `SELECT finding,outcome,reason,risk FROM portal_email_seen WHERE workspace=? ORDER BY at DESC LIMIT 100`, ws)
		if err != nil {
			failure(w, 503, "Email finding outcomes unavailable")
			return true
		}
		defer cleanup.Close(rows)
		values := []map[string]string{}
		for rows.Next() {
			var id, outcome, reason, risk string
			if err = rows.Scan(&id, &outcome, &reason, &risk); err != nil {
				break
			}
			values = append(values, map[string]string{"finding": id, "outcome": outcome, "reason": reason, "risk": risk})
		}
		if err != nil || rows.Err() != nil {
			failure(w, 503, "Email finding outcomes unavailable")
		} else {
			jsonReply(w, 200, values)
		}
	case (r.URL.Path == "/api/email/test" || r.URL.Path == "/api/email/audit") && r.Method == "POST":
		var req struct {
			Key               string    `json:"key"`
			Recipient         string    `json:"recipient"`
			Start             time.Time `json:"start"`
			End               time.Time `json:"end"`
			Message           string    `json:"message"`
			Invitation        string    `json:"invitation"`
			IncludeInvitation bool      `json:"includeInvitation"`
		}
		if !body(w, r, &req) {
			return true
		}
		if len(req.Key) < 16 || len(req.Key) > 100 || len(req.Message) > 4000 {
			failure(w, 400, "A stable request key and handoff message up to 4000 bytes are required")
			return true
		}
		if e.managed && !e.SenderReady() {
			failure(w, 503, "Sentinel email delivery is not configured; contact the service operator")
			return true
		}
		if err = validateEmail(&c.EmailConfig); err != nil {
			failure(w, 400, "Save valid SMTP settings before sending")
			return true
		}
		var id string
		if strings.HasSuffix(r.URL.Path, "/test") {
			id, err = e.queue(r.Context(), ws, c, "test", "", "test:"+req.Key, "Sentinel test email - "+c.NetworkName, "This is a requested Sentinel SMTP test. From is the configured Sentinel sender. Reply-To is the manager's address. Mail-server acceptance does not prove inbox placement.", []string{c.ReplyTo}, nil)
		} else {
			if req.IncludeInvitation {
				req.Invitation = "create"
			} else if req.Invitation == "create" {
				failure(w, 400, "Choose whether to include a workspace invitation")
				return true
			}
			id, err = e.audit(r.Context(), ws, c, req.Start, req.End, req.Recipient, u.Name+" ("+u.Email+")", req.Message, "manual:"+req.Key, req.Invitation)
		}
		if err != nil {
			failure(w, 400, err.Error())
		} else {
			jsonReply(w, 202, map[string]string{"id": id, "state": "queued"})
		}
	default:
		failure(w, 405, "Unsupported email action")
	}
	return true
}

// Run processes scheduled work until the context ends.
func (e *EmailService) Run(ctx context.Context) {
	timer := time.NewTicker(5 * time.Second)
	defer timer.Stop()
	for {
		e.Tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
	}
}

// Tick processes one email scheduling and delivery cycle.
func (e *EmailService) Tick(ctx context.Context) {
	for i := 0; i < 2 && ctx.Err() == nil; i++ {
		if !e.deliverPasswordReset(ctx) {
			break
		}
	}
	e.mu.Lock()
	rows, err := e.server.Store.db.QueryContext(ctx, `SELECT workspace FROM portal_email_config`)
	if err != nil {
		e.mu.Unlock()
		return
	}
	workspaces := []string{}
	for rows.Next() {
		var ws string
		if rows.Scan(&ws) == nil {
			workspaces = append(workspaces, ws)
		}
	}
	cleanup.Close(rows)
	for _, ws := range workspaces {
		if ctx.Err() != nil {
			break
		}
		c, err := e.load(ctx, ws)
		if err == nil {
			e.produce(ctx, ws, c)
		}
	}
	e.mu.Unlock()
	// Bounded work per tick. Other workers cannot enter while this service is active.
	for i := 0; i < 5 && ctx.Err() == nil; i++ {
		if !e.deliver(ctx) {
			break
		}
	}
}
func (e *EmailService) record(ctx context.Context, ws, id, risk, outcome, reason string) {
	_, _ = e.server.Store.db.ExecContext(ctx, `INSERT INTO portal_email_seen(workspace,finding,risk,outcome,reason,at) VALUES(?,?,?,?,?,?) ON CONFLICT(workspace,finding) DO UPDATE SET risk=excluded.risk,outcome=excluded.outcome,reason=excluded.reason,at=excluded.at`, ws, id, risk, outcome, reason, e.server.Store.now().Unix())
}
func (e *EmailService) produce(ctx context.Context, ws string, c savedEmail) {
	b, err := e.server.backend(ws)
	if err != nil {
		return
	}
	changes, err := (Reader{Source: b.Changes, Store: e.server.Store, Workspace: ws}).ListSummaries(ctx)
	if err != nil {
		return
	}
	now := e.server.Store.now().UTC()
	state, _ := e.server.Store.Collector(ctx, ws)
	for _, v := range changes {
		if !c.Immediate {
			continue
		}
		var prior, outcome string
		var at int64
		_ = e.server.Store.db.QueryRowContext(ctx, `SELECT risk,outcome,at FROM portal_email_seen WHERE workspace=? AND finding=?`, ws, v.ID).Scan(&prior, &outcome, &at)
		if v.CreatedAt.Unix() < c.Activated && prior == "" {
			e.record(ctx, ws, v.ID, string(v.Risk), "historical", "Finding existed before email activation; available in digests")
			continue
		}
		if prior != "" && rank(string(v.Risk)) <= rank(prior) {
			continue
		}
		risk := string(v.Risk)
		if rank(risk) < rank(c.Minimum) {
			e.record(ctx, ws, v.ID, risk, "excluded_policy", "Below configured email severity threshold")
			continue
		}
		if !state.Connected || !state.CaptureHealthy {
			e.record(ctx, ws, v.ID, risk, "deferred", "Collector is not currently capturing; historical/catch-up findings remain available for digests")
			continue
		}
		prefix := "alert:" + hash(v.DeviceID+"\n"+v.Summary) + ":" + risk + ":"
		var recent int
		_ = e.server.Store.db.QueryRowContext(ctx, `SELECT count(*) FROM portal_email_deliveries WHERE workspace=? AND dedup LIKE ? AND created>?`, ws, prefix+"%", now.Add(-time.Duration(c.CooldownMinutes)*time.Minute).Unix()).Scan(&recent)
		if recent > 0 {
			e.record(ctx, ws, v.ID, risk, "suppressed_cooldown", "Equivalent event and severity within email cooldown")
			continue
		}
		var used int
		_ = e.server.Store.db.QueryRowContext(ctx, `SELECT count(*) FROM portal_email_deliveries WHERE workspace=? AND kind='alert' AND created>?`, ws, now.Add(-time.Hour).Unix()).Scan(&used)
		if used >= c.HourlyLimit {
			e.record(ctx, ws, v.ID, risk, "deferred", "Hourly email limit reached; included in the next enabled digest")
			continue
		}
		full, err := b.Changes.Get(ctx, v.ID)
		if err != nil {
			continue
		}
		latest := time.Time{}
		for _, o := range full.Evidence {
			if o.ObservedAt.After(latest) {
				latest = o.ObservedAt
			}
		}
		if latest.IsZero() || latest.Before(now.Add(-15*time.Minute)) {
			e.record(ctx, ws, v.ID, risk, "deferred", "Historical evidence; not presented as fresh live activity")
			continue
		}
		device := full.DeviceID
		// Identity labels are resolved from this workspace only, using the existing devices view.
		rec := httptest.NewRecorder()
		b.Handler.ServeHTTP(rec, httptest.NewRequest("GET", "http://portal.internal/api/devices", nil).WithContext(ctx))
		var devices []struct {
			DeviceID string `json:"deviceId"`
			Name     string `json:"name"`
		}
		if json.Unmarshal(rec.Body.Bytes(), &devices) == nil {
			for _, d := range devices {
				if d.DeviceID == device && d.Name != "" {
					device = d.Name + " (" + device + ")"
					break
				}
			}
		}
		reasons := "No additional risk rationale recorded"
		if full.RiskAssessment != nil {
			reasons = full.RiskAssessment.Reason + "\n" + strings.Join(full.RiskAssessment.Factors, "\n")
		}
		text := fmt.Sprintf("Network: %s\nDevice: %s\nSeverity: %s\nDetected: %s\n%s\n\nAssessment:\n%s\n\nOpen finding: %s/?workspace=%s&finding=%s\nBehavioral novelty is not proof of compromise. Reply manually to contact %s.", c.NetworkName, device, risk, full.CreatedAt.UTC().Format(time.RFC3339), full.Summary, reasons, c.BaseURL, url.QueryEscape(ws), url.QueryEscape(full.ID), c.ManagerName)
		if state.Demo {
			text = "SIMULATED NETWORK DATA - application email delivery is real.\n\n" + text
		}
		_, err = e.queue(ctx, ws, c, "alert", v.ID, prefix+hash(v.ID), "Sentinel finding alert ["+risk+"] - "+c.NetworkName, text, c.Alerts, nil)
		if err == nil {
			e.record(ctx, ws, v.ID, risk, "queued", "See separate email delivery record for actual SMTP outcome")
		} else {
			e.record(ctx, ws, v.ID, risk, "deferred", "Email queue limit or storage error; retained for the next enabled digest")
		}
	}
	if c.DigestSchedule != "off" && c.NextDigest > 0 && c.NextDigest <= now.Unix() {
		text := "Sentinel grouped findings digest - " + c.NetworkName + "\nAll times UTC. New means not included in a previously mail-server-accepted digest.\n"
		if state.Demo {
			text = "SIMULATED NETWORK DATA\n" + text
		}
		groups := map[string][]string{}
		counts := map[string]int{}
		newCounts := map[string]int{}
		deferredCounts := map[string]int{}
		ids := []string{}
		for _, v := range changes {
			var count int
			_ = e.server.Store.db.QueryRowContext(ctx, `SELECT count(*) FROM portal_email_digest_items i JOIN portal_email_deliveries d ON d.id=i.delivery WHERE d.workspace=? AND i.finding=? AND d.state IN ('accepted','simulated')`, ws, v.ID).Scan(&count)
			label := "NEW"
			if count > 0 {
				label = "PREVIOUSLY REPORTED"
			}
			var outcome, reason string
			_ = e.server.Store.db.QueryRowContext(ctx, `SELECT outcome,reason FROM portal_email_seen WHERE workspace=? AND finding=?`, ws, v.ID).Scan(&outcome, &reason)
			key := v.DeviceID + " / " + string(v.Risk) + " / " + string(v.Status)
			counts[key]++
			if count == 0 {
				newCounts[key]++
			}
			if outcome == "deferred" {
				deferredCounts[key]++
			}
			if len(groups[key]) < 3 {
				groups[key] = append(groups[key], fmt.Sprintf("  %s: %s [%s: %s]\n  %s/?workspace=%s&finding=%s", label, v.Summary, outcome, reason, c.BaseURL, url.QueryEscape(ws), url.QueryEscape(v.ID)))
			}
			ids = append(ids, v.ID)
		}
		keys := []string{}
		for key := range groups {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		text += fmt.Sprintf("\n%d findings across %d device/severity/review groups. Up to three examples per group; complete evidence remains in Sentinel.\n", len(ids), len(keys))
		for i, key := range keys {
			if i >= 100 {
				text += "\nAdditional groups omitted from email for size. Open Sentinel to inspect all findings.\n"
				break
			}
			text += fmt.Sprintf("\n%s\n%d total; %d NEW; %d PREVIOUSLY REPORTED; %d deferred\n", key, counts[key], newCounts[key], counts[key]-newCounts[key], deferredCounts[key]) + strings.Join(groups[key], "\n")
		}
		if len(ids) == 0 {
			text += "\nNo findings recorded."
		}
		_, err := e.queue(ctx, ws, c, "digest", "", fmt.Sprintf("digest:%d", c.NextDigest), "Sentinel grouped findings digest - "+c.NetworkName, text, c.Digests, nil, ids)
		if err == nil {
			c.NextDigest = nextMail(now, c.DigestSchedule, c.HourUTC, c.WeekdayUTC)
			c.ScheduleError = ""
			_ = e.save(ctx, ws, c)
		} else {
			c.ScheduleError = "Finding digest could not be queued: queue or message size limit, or storage unavailable"
			_ = e.save(ctx, ws, c)
		}
	}
	if c.AuditEnabled && c.AuditSchedule != "off" && c.NextAudit > 0 && c.NextAudit <= now.Unix() {
		ok := true
		for _, recipient := range c.Audits {
			_, err = e.audit(ctx, ws, c, now.Add(-time.Duration(c.AuditHours)*time.Hour), now, recipient, "Scheduled Sentinel delivery", "Scheduled audit; observations may be historical if the collector is offline.", fmt.Sprintf("scheduled:%d:%s", c.NextAudit, recipient))
			if err != nil {
				ok = false
			}
		}
		if ok {
			c.NextAudit = nextMail(now, c.AuditSchedule, c.HourUTC, c.WeekdayUTC)
			c.ScheduleError = ""
			_ = e.save(ctx, ws, c)
		} else {
			c.ScheduleError = "Scheduled audit could not be queued: check report period, queue capacity and storage"
			_ = e.save(ctx, ws, c)
		}
	}
}
func (e *EmailService) deliver(ctx context.Context) bool {
	// Serialize selecting/submitting a message with owner settings resets.
	e.mu.Lock()
	defer e.mu.Unlock()
	var id, ws, raw, recipients, kind, dedup string
	var wire []byte
	var attempts int
	err := e.server.Store.db.QueryRowContext(ctx, `SELECT id,workspace,settings,recipients,wire,attempts,kind,dedup FROM portal_email_deliveries WHERE state IN ('queued','retry') AND due<=? ORDER BY created,rowid LIMIT 1`, e.server.Store.now().Unix()).Scan(&id, &ws, &raw, &recipients, &wire, &attempts, &kind, &dedup)
	if err != nil {
		return false
	}
	var c savedEmail
	var to []string
	if json.Unmarshal([]byte(raw), &c) != nil || json.Unmarshal([]byte(recipients), &to) != nil || len(to) == 0 {
		return false
	}
	if kind == "invitation" || c.InviteHash != "" {
		inviteHash, inviteEmail := c.InviteHash, c.InviteEmail
		if kind == "invitation" {
			inviteHash, inviteEmail = strings.TrimPrefix(dedup, "invite:"), to[0]
		}
		var valid int
		err = e.server.Store.db.QueryRowContext(ctx, `SELECT count(*) FROM portal_invites WHERE token=? AND workspace=? AND email=? AND used=0 AND expires>?`, inviteHash, ws, inviteEmail, e.server.Store.now().Unix()).Scan(&valid)
		if err != nil {
			return false
		}
		if valid != 1 {
			_, _ = e.server.Store.db.ExecContext(ctx, `UPDATE portal_email_deliveries SET state='cancelled',error='Invitation expired, was accepted, or was revoked before submission' WHERE id=?`, id)
			return true
		}
	}
	password, err := e.unseal(ws, c.Cipher)
	if e.managed {
		if (!e.server.demoEmail() && c.From != e.managedSenderAddress()) || !e.SenderReady() {
			_, _ = e.server.Store.db.ExecContext(ctx, `UPDATE portal_email_deliveries SET state='failed',error='Service sender unavailable or changed; request a new email' WHERE id=?`, id)
			return true
		}
		e.applySender(&c)
		password = e.senderPassword
		err = nil
	}
	if err != nil {
		_, _ = e.server.Store.db.ExecContext(ctx, `UPDATE portal_email_deliveries SET state='failed',error='Saved SMTP credential cannot be decrypted; restore email key or configure again' WHERE id=?`, id)
		return true
	}
	if _, err = e.server.Store.db.ExecContext(ctx, `UPDATE portal_email_deliveries SET state='sending',attempts=attempts+1 WHERE id=?`, id); err != nil {
		return false
	}
	deadline, cancel := context.WithTimeout(ctx, 25*time.Second)
	err = e.transmit(deadline, c.EmailConfig, password, to, wire)
	cancel()
	state, message := "accepted", "Mail server accepted the message; inbox placement and reading are not confirmed"
	if e.server.demoEmail() {
		state, message = "simulated", "Demo preview saved locally. No email was sent."
	}
	due := e.server.Store.now().Unix()
	if err != nil {
		state, message = "failed", "SMTP send failed; review sender settings"
		var failure *MailFailure
		if errors.As(err, &failure) {
			message = failure.Category
			if failure.Uncertain {
				state = "uncertain"
				message += "; inspect recipient mailbox before sending again"
			} else if failure.Temporary && attempts < 4 {
				state = "retry"
				due += int64(30 * (1 << attempts))
			}
		}
	}
	// Use a short independent context so shutdown after SMTP acceptance can persist the outcome.
	persist, finish := context.WithTimeout(context.Background(), 3*time.Second)
	defer finish()
	_, _ = e.server.Store.db.ExecContext(persist, `UPDATE portal_email_deliveries SET state=?,error=?,due=? WHERE id=?`, state, message, due, id)
	return true
}
