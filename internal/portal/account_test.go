package portal

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestChangeOwnPasswordRequiresReauthenticationAndRevokesEverySession(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	u := registerTest(t, s, "owner@example.test")
	other := registerTest(t, s, "other@example.test")
	h := New(s, nil, http.NotFoundHandler())
	a, b := logged(t, s, u), logged(t, s, u)
	path := "/api/portal/account/password"
	payload := map[string]string{"currentPassword": testPassword, "newPassword": "a-new-password-for-testing"}
	if w := request(h, browser{}, "POST", path, "", payload, true); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := request(h, a, "POST", path, "", payload, false); w.Code != 403 {
		t.Fatal("CSRF accepted", w.Code)
	}
	payload["currentPassword"] = "incorrect"
	if w := request(h, a, "POST", path, "", payload, true); w.Code != 403 {
		t.Fatal(w.Code)
	}
	payload["currentPassword"] = testPassword
	payload["newPassword"] = "short"
	if w := request(h, a, "POST", path, "", payload, true); w.Code != 400 {
		t.Fatal(w.Code)
	}
	payload["newPassword"] = "a-new-password-for-testing"
	w := request(h, a, "POST", path, "", payload, true)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, err := s.Login(ctx, u.Email, testPassword); err == nil {
		t.Fatal("old password accepted")
	}
	if _, err := s.Login(ctx, u.Email, payload["newPassword"]); err != nil {
		t.Fatal(err)
	}
	for _, session := range []browser{a, b} {
		if w := request(h, session, "GET", "/api/portal/me", "", nil, false); w.Code != 401 {
			t.Fatal("old session survived", w.Code)
		}
	}
	if _, err := s.Login(ctx, other.Email, testPassword); err != nil {
		t.Fatal("other account changed", err)
	}
	if strings.Contains(w.Body.String(), payload["newPassword"]) {
		t.Fatal("password exposed")
	}
}
func TestDeleteAccountClosesOnlyOwnedWorkspacesAndAnonymizesSharedComments(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	u := registerTest(t, s, "owner@example.test")
	other := registerTest(t, s, "other@example.test")
	owned, shared := own(t, s, u), own(t, s, other)
	key, err := s.Pair(ctx, owned)
	if err != nil {
		t.Fatal(err)
	}
	_ = key
	token, err := s.Invite(ctx, owned, other.Email)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Accept(ctx, other, token); err != nil {
		t.Fatal(err)
	}
	token, err = s.Invite(ctx, shared, u.Email)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Accept(ctx, u, token); err != nil {
		t.Fatal(err)
	}
	if err = s.Append(ctx, shared, "finding", u, "Retained investigation", "reviewing"); err != nil {
		t.Fatal(err)
	}
	h := New(s, nil, http.NotFoundHandler())
	e, err := OpenEmailService(h, filepath.Join(t.TempDir(), "email.key"))
	if err != nil {
		t.Fatal(err)
	}
	h.Email = e
	if _, err = s.db.Exec(`INSERT INTO portal_email_config VALUES(?,'private settings')`, owned); err != nil {
		t.Fatal(err)
	}
	session := logged(t, s, u)
	otherSession := logged(t, s, other)
	payload := map[string]string{"currentPassword": testPassword, "confirmation": "incorrect"}
	if w := request(h, session, "POST", "/api/portal/account/delete", "", payload, true); w.Code != 400 {
		t.Fatal(w.Code)
	}
	payload["confirmation"] = "DELETE MY ACCOUNT"
	payload["currentPassword"] = "incorrect"
	if w := request(h, session, "POST", "/api/portal/account/delete", "", payload, true); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if _, err = s.Login(ctx, u.Email, testPassword); err != nil {
		t.Fatal("account altered after failed request")
	}
	payload["currentPassword"] = testPassword
	w := request(h, session, "POST", "/api/portal/account/delete", "", payload, true)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, err = s.Login(ctx, u.Email, testPassword); err == nil {
		t.Fatal("deleted account signs in")
	}
	if w = request(h, session, "GET", "/api/portal/me", "", nil, false); w.Code != 401 {
		t.Fatal("deleted session survived")
	}
	if w = request(h, otherSession, "GET", "/api/portal/me", "", nil, false); w.Code != 200 {
		t.Fatal("unrelated account deleted")
	}
	for _, table := range []string{"portal_members", "portal_collectors", "portal_invites", "portal_email_config"} {
		var count int
		if err = s.db.QueryRow(`SELECT count(*) FROM `+table+` WHERE workspace=?`, owned).Scan(&count); err != nil || count != 0 {
			t.Fatal("owned data survived", table, count, err)
		}
	}
	list, err := s.Workspaces(ctx, other)
	if err != nil || len(list) != 1 || list[0].ID != shared {
		t.Fatal("wrong workspaces retained", list, err)
	}
	events, err := s.Events(ctx, shared, "finding")
	if err != nil || len(events) != 1 || events[0].Author != "Deleted account" || events[0].AuthorID != "" {
		t.Fatal("shared attribution not anonymized", events, err)
	}
}
func TestDeleteAccountRollsBackOnFailure(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	u := registerTest(t, s, "owner@example.test")
	ws := own(t, s, u)
	if _, err := s.db.Exec(`CREATE TRIGGER fail_delete BEFORE DELETE ON portal_users BEGIN SELECT RAISE(ABORT,'test failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeleteAccount(ctx, u, testPassword); err == nil {
		t.Fatal("expected failure")
	}
	if _, err := s.Login(ctx, u.Email, testPassword); err != nil {
		t.Fatal("account partially deleted")
	}
	if role, err := s.Role(ctx, u.ID, ws); err != nil || role != "owner" {
		t.Fatal("membership partially deleted")
	}
}

func TestDeletedDemoAccountIsNotReseededAndChangedPasswordSurvivesRestart(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	dir := t.TempDir()
	credential := filepath.Join(dir, "collector-key.txt")
	if err := s.SeedDemoAccounts(ctx, dir, credential); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "demo-accounts.json"))
	if err != nil {
		t.Fatal(err)
	}
	var accounts []struct{ Email, Password string }
	if err = json.Unmarshal(raw, &accounts); err != nil {
		t.Fatal(err)
	}
	manager, err := s.Login(ctx, accounts[0].Email, accounts[0].Password)
	if err != nil {
		t.Fatal(err)
	}
	tech, err := s.Login(ctx, accounts[1].Email, accounts[1].Password)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ChangePassword(ctx, tech, accounts[1].Password, "updated-technician-password"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.DeleteAccount(ctx, manager, accounts[0].Password); err != nil {
		t.Fatal(err)
	}
	if err = s.SeedDemoAccounts(ctx, dir, credential); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Login(ctx, manager.Email, accounts[0].Password); err == nil {
		t.Fatal("deleted demo account recreated")
	}
	if _, err = s.Login(ctx, tech.Email, "updated-technician-password"); err != nil {
		t.Fatal("changed demo password lost")
	}
}
