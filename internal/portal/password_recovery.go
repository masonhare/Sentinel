package portal

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"time"

	"project-sentinel/internal/cleanup"
)

const recoveryNotice = "If an account matches that email, a password reset link will be sent. Check your inbox and spam folder."

// Links use only the operator's configured origin, never the request Host header.
func (s *Server) recoveryURL(token string) (string, error) {
	u, err := url.Parse(s.PublicURL)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1"))) {
		return "", errors.New("password recovery requires a configured HTTPS portal URL")
	}
	u.Path, u.RawPath, u.RawQuery = "/", "", ""
	// A fragment keeps the secret out of web-server request URLs and referrers.
	u.Fragment = "reset=" + token
	return u.String(), nil
}

func (s *Server) passwordRecovery(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path != "/api/portal/forgot-password" && r.URL.Path != "/api/portal/reset-password" {
		return false
	}
	if r.Method != "POST" {
		w.Header().Set("Allow", "POST")
		failure(w, 405, "use POST")
		return true
	}
	client, _, _ := net.SplitHostPort(r.RemoteAddr)
	if !s.Store.Attempt(r.Context(), "recovery-client:"+client) {
		failure(w, 429, "Too many attempts. Try again in 15 minutes.")
		return true
	}
	if r.URL.Path == "/api/portal/forgot-password" {
		var req struct {
			Email string `json:"email"`
		}
		if !body(w, r, &req) {
			return true
		}
		address, err := email(req.Email)
		if err != nil {
			failure(w, 400, "Enter your account email address.")
			return true
		}
		if s.Email == nil || !s.Email.SenderReady() {
			failure(w, 503, "Password reset email is unavailable. Contact the Sentinel operator to configure the automated sender.")
			return true
		}
		if _, err = s.recoveryURL(""); err != nil {
			failure(w, 503, "Password recovery is unavailable. Contact the Sentinel operator to configure the portal HTTPS address.")
			return true
		}
		// Per-address throttling is indistinguishable for known and unknown accounts.
		if s.Store.Attempt(r.Context(), "recovery-address:"+address) {
			if err = s.Email.queuePasswordReset(r.Context(), address); err != nil {
				failure(w, 503, "Could not request a reset email. Try again.")
				return true
			}
		}
		notice := recoveryNotice
		if s.demoEmail() {
			notice = "Demo mode: if this account exists, a reset email preview will be saved in the server computer's demo-mail folder. No email will be sent."
		}
		jsonReply(w, 200, map[string]string{"message": notice})
		return true
	}
	var req struct {
		Token    string `json:"token"`
		Password string `json:"newPassword"`
	}
	if !body(w, r, &req) {
		return true
	}
	if len(req.Token) < 20 || len(req.Token) > 256 {
		failure(w, 400, "This reset link is invalid or expired. Request a new one.")
		return true
	}
	if len(req.Password) < 12 || len(req.Password) > 1024 {
		failure(w, 400, "Use a password of 12–1024 characters.")
		return true
	}
	if err := s.Store.resetPassword(r.Context(), req.Token, req.Password); err != nil {
		if errors.Is(err, ErrDenied) {
			failure(w, 400, "This reset link is invalid or expired. Request a new one.")
		} else {
			failure(w, 503, "Could not update your password. Try again.")
		}
		return true
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Path: "/", MaxAge: -1, HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
	jsonReply(w, 200, map[string]string{"message": "Password changed. Sign in with your new password."})
	return true
}

func (e *EmailService) queuePasswordReset(ctx context.Context, address string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	token := secret()
	link, err := e.server.recoveryURL(token)
	if err != nil {
		return err
	}
	c := savedEmail{}
	e.applySender(&c)
	c.ReplyTo = c.From
	now := e.server.Store.now()
	wire, err := mailWire(c.EmailConfig, secret(), "Reset your Sentinel password", []string{address},
		"Someone requested a password reset for your Sentinel account.\n\nChoose a new password:\n"+link+"\n\nThis link expires in 30 minutes and works once. Open it while connected to the Sentinel host's LAN. If you did not request this, ignore this email; your password has not changed.\n", nil, now)
	if err != nil {
		return err
	}
	encrypted, err := e.seal("password-reset", string(wire))
	if err != nil {
		return err
	}
	_, err = e.server.Store.db.ExecContext(ctx, `DELETE FROM portal_password_resets WHERE expires<=?`, now.Unix())
	if err != nil {
		return err
	}
	_, err = e.server.Store.db.ExecContext(ctx, `INSERT INTO portal_password_resets(token,user_id,salt,address,sender,wire,created,expires,state,due)
SELECT ?,id,salt,email,?,?,?,?, 'queued',? FROM portal_users WHERE email=?
AND NOT EXISTS(SELECT 1 FROM portal_disabled WHERE user_id=portal_users.id)
AND NOT EXISTS(SELECT 1 FROM portal_password_resets WHERE user_id=portal_users.id AND created>?)`,
		hash(token), c.From, encrypted, now.Unix(), now.Add(30*time.Minute).Unix(), now.Unix(), address, now.Add(-time.Minute).Unix())
	return err
}

func (s *Store) resetPassword(ctx context.Context, token, next string) error {
	// Hash before looking up the token, keeping invalid-token work comparable.
	salt := secret()
	digest, err := password(next, salt)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer cleanup.Rollback(tx)
	var user string
	err = tx.QueryRowContext(ctx, `SELECT u.id FROM portal_password_resets r JOIN portal_users u ON u.id=r.user_id AND u.salt=r.salt WHERE r.token=? AND r.expires>? AND NOT EXISTS(SELECT 1 FROM portal_disabled WHERE user_id=u.id)`, hash(token), s.now().Unix()).Scan(&user)
	if err != nil {
		return ErrDenied
	}
	if _, err = tx.ExecContext(ctx, `UPDATE portal_users SET salt=?,password=? WHERE id=?`, salt, digest, user); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM portal_sessions WHERE user_id=?`, user); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM portal_password_resets WHERE user_id=?`, user); err != nil {
		return err
	}
	return tx.Commit()
}

// Reset mail has a separate encrypted queue, independent of workspace alerts and
// preferences. An uncertain submission is not retried automatically.
func (e *EmailService) deliverPasswordReset(ctx context.Context) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.SenderReady() {
		return false
	}
	now := e.server.Store.now().Unix()
	_, _ = e.server.Store.db.ExecContext(ctx, `DELETE FROM portal_password_resets WHERE expires<=? OR NOT EXISTS(SELECT 1 FROM portal_users WHERE id=user_id AND salt=portal_password_resets.salt AND NOT EXISTS(SELECT 1 FROM portal_disabled WHERE user_id=portal_users.id))`, now)
	var token, address, sender, encrypted string
	var attempts int
	err := e.server.Store.db.QueryRowContext(ctx, `SELECT token,address,sender,wire,attempts FROM portal_password_resets WHERE state='queued' AND due<=? ORDER BY created LIMIT 1`, now).Scan(&token, &address, &sender, &encrypted, &attempts)
	if err != nil {
		return false
	}
	wire, err := e.unseal("password-reset", encrypted)
	if err != nil || (!e.server.demoEmail() && sender != e.managedSenderAddress()) {
		_, _ = e.server.Store.db.ExecContext(ctx, `UPDATE portal_password_resets SET state='failed',wire='' WHERE token=?`, token)
		return true
	}
	if _, err = e.server.Store.db.ExecContext(ctx, `UPDATE portal_password_resets SET state='sending',attempts=attempts+1 WHERE token=?`, token); err != nil {
		return false
	}
	c := savedEmail{}
	e.applySender(&c)
	c.ReplyTo = c.From
	err = e.transmit(ctx, c.EmailConfig, e.senderPassword, []string{address}, []byte(wire))
	state := "sent"
	if e.server.demoEmail() {
		state = "simulated"
	}
	if err != nil {
		state = "failed"
		var failure *MailFailure
		if errors.As(err, &failure) && failure.Temporary && !failure.Uncertain && attempts < 2 {
			state = "queued"
		}
	}
	if state == "queued" {
		_, _ = e.server.Store.db.ExecContext(ctx, `UPDATE portal_password_resets SET state=?,due=? WHERE token=?`, state, now+60, token)
	} else {
		_, _ = e.server.Store.db.ExecContext(ctx, `UPDATE portal_password_resets SET state=?,wire='' WHERE token=?`, state, token)
	}
	return true
}
