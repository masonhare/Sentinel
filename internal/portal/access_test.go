package portal

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestPrivateLinkSingleUseAndTargetedInvitations(t *testing.T) {
	f := emailSetup(t)
	ctx := context.Background()
	token, err := f.s.Invite(ctx, f.ws, "")
	if err != nil {
		t.Fatal(err)
	}
	details, err := f.s.Invitation(ctx, token)
	if err != nil || details.Email != "" {
		t.Fatal("unbound link unavailable", err)
	}
	bob, err := f.s.Register(ctx, "Bob", "bob@example.test", "password-long-enough", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if err = f.s.Accept(ctx, bob, token); err != nil {
		t.Fatal(err)
	}
	if err = f.s.Accept(ctx, f.owner, token); err == nil {
		t.Fatal("link reused")
	}
	link, err := f.s.Invite(ctx, f.ws, "")
	if err != nil {
		t.Fatal(err)
	}
	user, err := f.s.Register(ctx, "New IT", "new@example.test", "password-long-enough", link, false)
	if err != nil {
		t.Fatal(err)
	}
	spaces, err := f.s.Workspaces(ctx, user)
	if err != nil || len(spaces) != 2 {
		t.Fatal("registration did not retain own workspace", err)
	}
	if _, err = f.s.Invitation(ctx, link); err == nil {
		t.Fatal("registration did not consume link")
	}
	targeted, err := f.s.Invite(ctx, f.ws, "different@example.test")
	if err != nil {
		t.Fatal(err)
	}
	if err = f.s.Accept(ctx, bob, targeted); err == nil {
		t.Fatal("targeted invite accepted by wrong account")
	}
	access, err := f.s.Access(ctx, f.ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(access.Members) < 3 || len(access.Invitations) != 1 {
		t.Fatal("access lists incorrect")
	}
	by := logged(t, f.s, f.owner)
	res := request(f.h, by, "GET", "/api/portal/access", f.ws, nil, false)
	if res.Code != 200 || strings.Contains(res.Body.String(), targeted) {
		t.Fatal("access listing exposes private token", res.Code)
	}
	res = request(f.h, by, "POST", "/api/portal/revoke-invite", f.ws, map[string]string{"id": hash(targeted)}, true)
	if res.Code != 200 {
		t.Fatal(res.Code)
	}
	if err = f.s.Accept(ctx, bob, targeted); err == nil {
		t.Fatal("revoked link accepted")
	}
	res = request(f.h, logged(t, f.s, bob), "GET", "/api/portal/access", f.ws, nil, false)
	if res.Code != 403 {
		t.Fatal("investigator sees owner access controls", res.Code)
	}
}

func TestShareLinkAPIAndAudit(t *testing.T) {
	f := emailSetup(t)
	ctx := context.Background()
	owner := logged(t, f.s, f.owner)
	res := request(f.h, owner, "POST", "/api/portal/invite", f.ws, map[string]any{}, true)
	if res.Code != 200 {
		t.Fatal("email-less link creation failed", res.Code)
	}
	res = request(f.h, owner, "POST", "/api/portal/invite", f.ws, map[string]any{"sendEmail": true}, true)
	if res.Code != 400 {
		t.Fatal("email invitation accepted without address")
	}
	token, err := f.s.Invite(ctx, f.ws, "")
	if err != nil {
		t.Fatal(err)
	}
	id, err := f.e.audit(ctx, f.ws, f.c, f.now.Add(-time.Hour), f.now.Add(time.Minute), "it@example.test", "Manager", "Please investigate", "shared-audit", token)
	if err != nil {
		t.Fatal(err)
	}
	var wire []byte
	if err = f.s.db.QueryRow(`SELECT wire FROM portal_email_deliveries WHERE id=?`, id).Scan(&wire); err != nil {
		t.Fatal(err)
	}
	_, text, _ := emailText(t, wire)
	if !strings.Contains(text, "accepted once by a signed-in user") || !strings.Contains(text, "?invite="+token) {
		t.Fatal("shared invitation unclear in report")
	}
	if _, err = f.s.db.Exec(`UPDATE portal_invites SET expires=0 WHERE token=?`, hash(token)); err != nil {
		t.Fatal(err)
	}
	if err = f.s.Accept(ctx, f.owner, token); err == nil {
		t.Fatal("expired shared link accepted")
	}
}

func TestAuditCreatesInvitationAtomicallyAndOnlyOnce(t *testing.T) {
	f := emailSetup(t)
	owner := logged(t, f.s, f.owner)
	data := map[string]any{"key": "auto-invite-report-key", "recipient": "it@example.test", "start": f.now.Add(-time.Hour), "end": f.now.Add(time.Minute), "includeInvitation": true}
	res := request(f.h, owner, "POST", "/api/email/audit", f.ws, data, true)
	if res.Code != 202 {
		t.Fatal(res.Code, res.Body.String())
	}
	count := func() int {
		var n int
		if err := f.s.db.QueryRow(`SELECT count(*) FROM portal_invites WHERE workspace=?`, f.ws).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count() != 1 {
		t.Fatal("invitation not created")
	}
	var wire []byte
	if err := f.s.db.QueryRow(`SELECT wire FROM portal_email_deliveries WHERE workspace=? AND kind='audit'`, f.ws).Scan(&wire); err != nil {
		t.Fatal(err)
	}
	_, text, _ := emailText(t, wire)
	if !strings.Contains(text, "Accept invitation") || !strings.Contains(text, "?invite=") {
		t.Fatal("invitation missing from email")
	}
	res = request(f.h, owner, "POST", "/api/email/audit", f.ws, data, true)
	if res.Code != 202 || count() != 1 {
		t.Fatal("retry duplicated invitation", res.Code)
	}
	if _, err := f.s.db.Exec(`CREATE TRIGGER fail_audit_queue BEFORE INSERT ON portal_email_deliveries BEGIN SELECT RAISE(ABORT,'test queue failure'); END`); err != nil {
		t.Fatal(err)
	}
	data["key"] = "failed-auto-invite-key"
	res = request(f.h, owner, "POST", "/api/email/audit", f.ws, data, true)
	if res.Code != 400 || count() != 1 {
		t.Fatal("failed queue left invitation behind", res.Code)
	}
	if _, err := f.s.db.Exec(`DROP TRIGGER fail_audit_queue`); err != nil {
		t.Fatal(err)
	}
	data["key"] = "attachment-only-request"
	data["includeInvitation"] = false
	res = request(f.h, owner, "POST", "/api/email/audit", f.ws, data, true)
	if res.Code != 202 || count() != 1 {
		t.Fatal("attachment-only report created invitation", res.Code)
	}
}
