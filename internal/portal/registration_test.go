package portal

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestSignupWithoutSetupKeyIsIsolatedAndDuplicateIsActionable(t *testing.T) {
	s := openTest(t)
	owner := registerTest(t, s, "existing@example.test")
	clinic := own(t, s, owner)
	h := New(s, nil, http.NotFoundHandler())
	payload := map[string]string{"name": "New owner", "email": "new@example.test", "password": testPassword}
	w := request(h, browser{}, "POST", "/api/portal/register", "", payload, false)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	user, err := s.Login(context.Background(), payload["email"], testPassword)
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.Workspaces(context.Background(), user)
	if err != nil || len(list) != 1 || list[0].ID == clinic || list[0].Role != "owner" {
		t.Fatal("signup exposed existing workspace", list, err)
	}
	if _, err = s.Role(context.Background(), user.ID, clinic); err == nil {
		t.Fatal("new account can access another network")
	}
	w = request(h, browser{}, "POST", "/api/portal/register", "", payload, false)
	if w.Code != 409 || !strings.Contains(w.Body.String(), "Sign in instead") {
		t.Fatal("duplicate account error unclear", w.Code, w.Body.String())
	}
	w = request(h, browser{}, "POST", "/api/portal/login", "", map[string]string{"email": payload["email"], "password": "incorrect-password"}, false)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "Email or password is incorrect") {
		t.Fatal(w.Code, w.Body.String())
	}
}
func TestInvalidOptionalInvitationDoesNotCreateAccountOrGrantAccess(t *testing.T) {
	s := openTest(t)
	h := New(s, nil, http.NotFoundHandler())
	w := request(h, browser{}, "POST", "/api/portal/register", "", map[string]string{"name": "New owner", "email": "new@example.test", "password": testPassword, "invitation": "invalid"}, false)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "create your account without it") {
		t.Fatal(w.Code, w.Body.String())
	}
	var count int
	if err := s.db.QueryRow(`SELECT count(*) FROM portal_users WHERE email='new@example.test'`).Scan(&count); err != nil || count != 0 {
		t.Fatal("partial registration", count, err)
	}
}
