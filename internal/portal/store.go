// Package portal owns human identity and workspace membership. It never starts capture.
package portal

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"project-sentinel/internal/cleanup"
	"strings"
	"time"

	"modernc.org/sqlite"
)

// User identifies a portal account independently of workspace membership.
type User struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

// Workspace identifies a collection and the current account's access to it.
type Workspace struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Role             string   `json:"role"`
	CollectionStatus string   `json:"collectionStatus"`
	PreviousIDs      []string `json:"previousIDs,omitempty"`
}

// Event records an attributed workspace investigation action.
type Event struct {
	ID       int64  `json:"id"`
	AuthorID string `json:"authorId"`
	Author   string `json:"author"`
	At       string `json:"at"`
	Comment  string `json:"comment"`
	Status   string `json:"status"`
}

// Store owns portal account, workspace and session persistence.
type Store struct {
	db  *sql.DB
	now func() time.Time
}

// ErrDenied identifies unavailable or unauthorized portal records.
var ErrDenied = errors.New("access denied or record unavailable")

// Open opens persistent storage and initializes its required schema.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`PRAGMA busy_timeout=10000; PRAGMA journal_mode=WAL;
CREATE TABLE IF NOT EXISTS portal_users(id TEXT PRIMARY KEY,email TEXT UNIQUE NOT NULL,name TEXT NOT NULL,salt TEXT NOT NULL,password TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS portal_workspaces(id TEXT PRIMARY KEY,name TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS portal_members(workspace TEXT NOT NULL,user_id TEXT NOT NULL,role TEXT NOT NULL CHECK(role IN ('owner','investigator')),PRIMARY KEY(workspace,user_id));
CREATE TABLE IF NOT EXISTS portal_sessions(token TEXT PRIMARY KEY,user_id TEXT NOT NULL,csrf TEXT NOT NULL,expires INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS portal_invites(token TEXT PRIMARY KEY,workspace TEXT NOT NULL,email TEXT NOT NULL,expires INTEGER NOT NULL,used INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS portal_workspace_aliases(previous TEXT PRIMARY KEY,workspace TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS portal_events(id INTEGER PRIMARY KEY AUTOINCREMENT,workspace TEXT NOT NULL,finding TEXT NOT NULL,user_id TEXT NOT NULL,author TEXT NOT NULL,at TEXT NOT NULL,comment TEXT NOT NULL,status TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS portal_events_finding ON portal_events(workspace,finding,id);
CREATE TABLE IF NOT EXISTS portal_attempts(key TEXT PRIMARY KEY,count INTEGER NOT NULL,until_time INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS portal_password_resets(token TEXT PRIMARY KEY,user_id TEXT NOT NULL,salt TEXT NOT NULL,address TEXT NOT NULL,sender TEXT NOT NULL,wire TEXT NOT NULL,created INTEGER NOT NULL,expires INTEGER NOT NULL,state TEXT NOT NULL,attempts INTEGER NOT NULL DEFAULT 0,due INTEGER NOT NULL);`)
	if err != nil {
		cleanup.Close(db)
		return nil, err
	}
	if _, err = db.Exec(`CREATE TABLE IF NOT EXISTS portal_disabled(user_id TEXT PRIMARY KEY)`); err != nil {
		cleanup.Close(db)
		return nil, err
	}
	return &Store{db: db, now: time.Now}, nil
}

// Close releases the receiver's owned resources.
func (s *Store) Close() error { return s.db.Close() }
func secret() string          { return rand.Text() }
func hash(s string) string    { v := sha256.Sum256([]byte(s)); return hex.EncodeToString(v[:]) }
func email(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	a, e := mail.ParseAddress(s)
	if e != nil || a.Address != s || len(s) > 254 {
		return "", errors.New("enter a valid email address")
	}
	return s, nil
}
func password(raw, salt string) (string, error) {
	key, e := pbkdf2.Key(sha256.New, raw, []byte(salt), 600000, 32)
	return hex.EncodeToString(key), e
}

// ErrAccountExists identifies a duplicate sign-up without exposing database errors.
var ErrAccountExists = errors.New("account already exists")

// Register creates an isolated account. An optional invitation grants only its workspace access.
// This transaction also creates exactly one empty own-network workspace.
func (s *Store) Register(ctx context.Context, name, address, raw, invite string) (User, error) {
	address, e := email(address)
	if e != nil {
		return User{}, e
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 120 || len(raw) < 12 || len(raw) > 1024 {
		return User{}, errors.New("name required; password must contain 12-1024 bytes")
	}
	salt := secret()
	digest, e := password(raw, salt)
	if e != nil {
		return User{}, e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return User{}, e
	}
	defer cleanup.Rollback(tx)
	var ws string
	if invite != "" {
		e = tx.QueryRowContext(ctx, `SELECT workspace FROM portal_invites WHERE token=? AND (email=? OR email='') AND used=0 AND expires>?`, hash(invite), address, s.now().Unix()).Scan(&ws)
		if e != nil {
			return User{}, ErrDenied
		}
	}
	u := User{secret(), address, name}
	own := secret()
	if _, e = tx.ExecContext(ctx, `INSERT INTO portal_users VALUES(?,?,?,?,?)`, u.ID, u.Email, u.Name, salt, digest); e != nil {
		var constraint *sqlite.Error
		if errors.As(e, &constraint) && constraint.Code() == 2067 {
			return User{}, ErrAccountExists
		}
		return User{}, e
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO portal_workspaces VALUES(?,?)`, own, "My network"); e != nil {
		return User{}, e
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO portal_members VALUES(?,?,?)`, own, u.ID, "owner"); e != nil {
		return User{}, e
	}
	if ws != "" {
		if _, e = tx.ExecContext(ctx, `INSERT INTO portal_members VALUES(?,?,?)`, ws, u.ID, "investigator"); e != nil {
			return User{}, e
		}
		if _, e = tx.ExecContext(ctx, `UPDATE portal_invites SET used=1 WHERE token=?`, hash(invite)); e != nil {
			return User{}, e
		}
	}
	return u, tx.Commit()
}

// Login validates account credentials and returns the matching user.
func (s *Store) Login(ctx context.Context, address, raw string) (User, error) {
	var u User
	var salt, want string
	err := s.db.QueryRowContext(ctx, `SELECT id,email,name,salt,password FROM portal_users WHERE email=?`, strings.ToLower(strings.TrimSpace(address))).Scan(&u.ID, &u.Email, &u.Name, &salt, &want)
	// Perform a password derivation even for unknown accounts.
	got, e := password(raw, salt)
	var disabled int
	disableErr := s.db.QueryRowContext(ctx, `SELECT count(*) FROM portal_disabled WHERE user_id=?`, u.ID).Scan(&disabled)
	if err != nil || e != nil || disableErr != nil || disabled != 0 || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		return User{}, ErrDenied
	}
	return u, nil
}

// Session creates an expiring account session and CSRF token.
func (s *Store) Session(ctx context.Context, u User) (string, string, error) {
	token, csrf := secret(), secret()
	_, err := s.db.ExecContext(ctx, `INSERT INTO portal_sessions VALUES(?,?,?,?)`, hash(token), u.ID, csrf, s.now().Add(12*time.Hour).Unix())
	return token, csrf, err
}

// Authenticate resolves a valid account session and its CSRF token.
func (s *Store) Authenticate(ctx context.Context, token string) (User, string, error) {
	var u User
	var csrf string
	err := s.db.QueryRowContext(ctx, `SELECT u.id,u.email,u.name,s.csrf FROM portal_sessions s JOIN portal_users u ON s.user_id=u.id WHERE s.token=? AND s.expires>? AND NOT EXISTS (SELECT 1 FROM portal_disabled d WHERE d.user_id=u.id)`, hash(token), s.now().Unix()).Scan(&u.ID, &u.Email, &u.Name, &csrf)
	return u, csrf, err
}

// Logout invalidates the supplied account session.
func (s *Store) Logout(ctx context.Context, token string) error {
	_, e := s.db.ExecContext(ctx, `DELETE FROM portal_sessions WHERE token=?`, hash(token))
	return e
}

// Workspaces lists the collections available to the account.
func (s *Store) Workspaces(ctx context.Context, u User) ([]Workspace, error) {
	r, e := s.db.QueryContext(ctx, `SELECT w.id,w.name,m.role FROM portal_members m JOIN portal_workspaces w ON w.id=m.workspace WHERE m.user_id=? ORDER BY CASE m.role WHEN 'owner' THEN 0 ELSE 1 END,w.name,w.id`, u.ID)
	if e != nil {
		return nil, e
	}
	defer cleanup.Close(r)
	out := []Workspace{}
	for r.Next() {
		var w Workspace
		if e = r.Scan(&w.ID, &w.Name, &w.Role); e != nil {
			return nil, e
		}
		w.CollectionStatus = "No collector configured"
		out = append(out, w)
	}
	if err := r.Err(); err != nil {
		return nil, err
	}
	cleanup.Close(r)
	for i := range out {
		state, err := s.Collector(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].CollectionStatus = state.Status
		aliases, err := s.db.QueryContext(ctx, `SELECT previous FROM portal_workspace_aliases WHERE workspace=?`, out[i].ID)
		if err != nil {
			return nil, err
		}
		for aliases.Next() {
			var id string
			if err = aliases.Scan(&id); err != nil {
				cleanup.Close(aliases)
				return nil, err
			}
			out[i].PreviousIDs = append(out[i].PreviousIDs, id)
		}
		if err = aliases.Err(); err != nil {
			cleanup.Close(aliases)
			return nil, err
		}
		cleanup.Close(aliases)

	}
	return out, nil
}

// Role returns the account's membership role in the requested workspace.
func (s *Store) Role(ctx context.Context, user, ws string) (string, error) {
	var role string
	e := s.db.QueryRowContext(ctx, `SELECT role FROM portal_members WHERE workspace=? AND user_id=?`, ws, user).Scan(&role)
	if e != nil {
		return "", ErrDenied
	}
	return role, nil
}

// Leave removes only the caller's investigator membership, retaining shared evidence.
func (s *Store) Leave(ctx context.Context, user, ws string) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM portal_members WHERE workspace=? AND user_id=? AND role='investigator'`, ws, user)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return ErrDenied
	}
	return nil
}

// Rename updates an owner workspace's display name.
func (s *Store) Rename(ctx context.Context, ws, name string) error {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 {
		return errors.New("workspace name must contain 1-100 bytes")
	}
	_, e := s.db.ExecContext(ctx, `UPDATE portal_workspaces SET name=? WHERE id=?`, name, ws)
	return e
}

// Invite creates an expiring invitation for an exact account email.
func (s *Store) Invite(ctx context.Context, ws, address string) (string, error) {
	a := ""
	var e error
	if strings.TrimSpace(address) != "" {
		a, e = email(address)
		if e != nil {
			return "", e
		}
	}
	token := secret()
	_, e = s.db.ExecContext(ctx, `INSERT INTO portal_invites(token,workspace,email,expires) VALUES(?,?,?,?)`, hash(token), ws, a, s.now().Add(48*time.Hour).Unix())
	return token, e
}

// InvitationDetails describes the access offered by a workspace invitation.
type InvitationDetails struct {
	WorkspaceName string    `json:"workspaceName"`
	Email         string    `json:"email"`
	Role          string    `json:"role"`
	Expires       time.Time `json:"expires"`
}

// Invitation identifies an offered membership without accepting it or creating a session.
func (s *Store) Invitation(ctx context.Context, token string) (InvitationDetails, error) {
	var details InvitationDetails
	if len(token) < 20 || len(token) > 100 {
		return details, ErrDenied
	}
	var expires int64
	err := s.db.QueryRowContext(ctx, `SELECT w.name,i.email,i.expires FROM portal_invites i JOIN portal_workspaces w ON w.id=i.workspace WHERE i.token=? AND i.used=0 AND i.expires>?`, hash(token), s.now().Unix()).Scan(&details.WorkspaceName, &details.Email, &expires)
	if err != nil {
		return details, ErrDenied
	}
	details.Role = "investigator"
	details.Expires = time.Unix(expires, 0).UTC()
	return details, nil
}

// Accept consumes an invitation addressed to the authenticated account.
func (s *Store) Accept(ctx context.Context, u User, token string) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer cleanup.Rollback(tx)
	var ws string
	if e = tx.QueryRowContext(ctx, `SELECT workspace FROM portal_invites WHERE token=? AND (email=? OR email='') AND used=0 AND expires>?`, hash(token), u.Email, s.now().Unix()).Scan(&ws); e != nil {
		return ErrDenied
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO portal_members VALUES(?,?,'investigator') ON CONFLICT DO NOTHING`, ws, u.ID); e != nil {
		return e
	}
	result, e := tx.ExecContext(ctx, `UPDATE portal_invites SET used=1 WHERE token=? AND used=0`, hash(token))
	if e != nil {
		return e
	}
	n, e := result.RowsAffected()
	if e != nil || n != 1 {
		return ErrDenied
	}
	return tx.Commit()
}

// Revoke removes a recipient's investigator access and pending invitations.
func (s *Store) Revoke(ctx context.Context, ws, address string) error {
	a, e := email(address)
	if e != nil {
		return e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer cleanup.Rollback(tx)
	if _, e = tx.ExecContext(ctx, `DELETE FROM portal_members WHERE workspace=? AND role='investigator' AND user_id IN (SELECT id FROM portal_users WHERE email=?)`, ws, a); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, `DELETE FROM portal_invites WHERE workspace=? AND email=?`, ws, a); e != nil {
		return e
	}
	return tx.Commit()
}

// Events returns saved investigation history for one finding.
func (s *Store) Events(ctx context.Context, ws, finding string) ([]Event, error) {
	r, e := s.db.QueryContext(ctx, `SELECT id,user_id,author,at,comment,status FROM portal_events WHERE workspace=? AND finding=? ORDER BY id`, ws, finding)
	if e != nil {
		return nil, e
	}
	defer cleanup.Close(r)
	out := []Event{}
	for r.Next() {
		var v Event
		if e = r.Scan(&v.ID, &v.AuthorID, &v.Author, &v.At, &v.Comment, &v.Status); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, r.Err()
}

// Append saves an attributed investigation comment or review outcome.
func (s *Store) Append(ctx context.Context, ws, finding string, u User, comment, status string) error {
	_, e := s.db.ExecContext(ctx, `INSERT INTO portal_events(workspace,finding,user_id,author,at,comment,status) VALUES(?,?,?,?,?,?,?)`, ws, finding, u.ID, u.Name, s.now().UTC().Format(time.RFC3339Nano), comment, status)
	return e
}

// Attempt is persisted and bounded per client plus email, including across restarts.
func (s *Store) Attempt(ctx context.Context, key string) bool {
	key = hash(key)
	now := s.now().Unix()
	// Expired records are not an unbounded history of submitted email addresses.
	if _, err := s.db.ExecContext(ctx, `DELETE FROM portal_attempts WHERE until_time<=?`, now); err != nil {
		return false
	}
	_, e := s.db.ExecContext(ctx, `INSERT INTO portal_attempts VALUES(?,1,?) ON CONFLICT(key) DO UPDATE SET count=CASE WHEN until_time<=? THEN 1 ELSE count+1 END,until_time=CASE WHEN until_time<=? THEN excluded.until_time ELSE until_time END`, key, now+900, now, now)
	if e != nil {
		return false
	}
	var n int
	if s.db.QueryRowContext(ctx, `SELECT count FROM portal_attempts WHERE key=?`, key).Scan(&n) != nil {
		return false
	}
	return n <= 15
}

// Recover is an offline local-operator action; it revokes every session for this account.
func (s *Store) Recover(ctx context.Context, address, raw string) error {
	if len(raw) < 12 || len(raw) > 1024 {
		return errors.New("password must contain 12-1024 bytes")
	}
	salt := secret()
	digest, e := password(raw, salt)
	if e != nil {
		return e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer cleanup.Rollback(tx)
	r, e := tx.ExecContext(ctx, `UPDATE portal_users SET salt=?,password=? WHERE email=?`, salt, digest, strings.ToLower(strings.TrimSpace(address)))
	if e != nil {
		return e
	}
	n, _ := r.RowsAffected()
	if n != 1 {
		return fmt.Errorf("account not found")
	}
	if _, e = tx.ExecContext(ctx, `DELETE FROM portal_sessions WHERE user_id IN (SELECT id FROM portal_users WHERE email=?)`, strings.ToLower(strings.TrimSpace(address))); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, `DELETE FROM portal_disabled WHERE user_id IN (SELECT id FROM portal_users WHERE email=?)`, strings.ToLower(strings.TrimSpace(address))); e != nil {
		return e
	}
	return tx.Commit()
}

// Disable is an offline local-operator action, separate from workspace revocation.
func (s *Store) Disable(ctx context.Context, address string) error {
	var id string
	if err := s.db.QueryRowContext(ctx, `SELECT id FROM portal_users WHERE email=?`, strings.ToLower(strings.TrimSpace(address))).Scan(&id); err != nil {
		return errors.New("account not found")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO portal_disabled VALUES(?) ON CONFLICT DO NOTHING`, id)
	return err
}
