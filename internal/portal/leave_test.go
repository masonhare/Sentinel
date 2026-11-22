package portal

import (
	"context"
	"net/http"
	"testing"
)

func TestInvestigatorLeavesOnlyTheirOwnMembership(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	owner := registerTest(t, s, "owner@example.test")
	tech := registerTest(t, s, "tech@example.test")
	other := registerTest(t, s, "other@example.test")
	outsider := registerTest(t, s, "outsider@example.test")
	ws := own(t, s, owner)
	for _, u := range []User{tech, other} {
		token, err := s.Invite(ctx, ws, u.Email)
		if err != nil {
			t.Fatal(err)
		}
		if err = s.Accept(ctx, u, token); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Append(ctx, ws, "finding", tech, "Saved investigation note", ""); err != nil {
		t.Fatal(err)
	}
	h := New(s, nil, http.NotFoundHandler())
	session := logged(t, s, tech)
	if res := request(h, session, "POST", "/api/portal/leave", ws, nil, false); res.Code != 403 {
		t.Fatal("missing CSRF accepted", res.Code)
	}
	if res := request(h, logged(t, s, owner), "POST", "/api/portal/leave", ws, nil, true); res.Code != 403 {
		t.Fatal("owner left", res.Code)
	}
	if res := request(h, logged(t, s, outsider), "POST", "/api/portal/leave", ws, nil, true); res.Code != 403 {
		t.Fatal("nonmember accepted", res.Code)
	}
	// Supplied identities cannot redirect the removal to a different member.
	if res := request(h, session, "POST", "/api/portal/leave", ws, map[string]string{"user": other.ID, "email": other.Email}, true); res.Code != 200 {
		t.Fatal("leave failed", res.Code, res.Body.String())
	}
	if _, err := s.Role(ctx, tech.ID, ws); err == nil {
		t.Fatal("membership retained")
	}
	for _, u := range []User{owner, other} {
		if _, err := s.Role(ctx, u.ID, ws); err != nil {
			t.Fatal("another member removed", err)
		}
	}
	spaces, err := s.Workspaces(ctx, tech)
	if err != nil || len(spaces) != 1 || spaces[0].Role != "owner" {
		t.Fatal("own workspace affected", spaces, err)
	}
	events, err := s.Events(ctx, ws, "finding")
	if err != nil || len(events) != 1 || events[0].Comment != "Saved investigation note" {
		t.Fatal("history lost", events, err)
	}
	if res := request(h, session, "GET", "/api/devices", ws, nil, false); res.Code != 403 {
		t.Fatal("former member still has access", res.Code)
	}
	if res := request(h, session, "POST", "/api/portal/leave", ws, nil, true); res.Code != 403 {
		t.Fatal("repeat leave accepted", res.Code)
	}
	token, err := s.Invite(ctx, ws, tech.Email)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Accept(ctx, tech, token); err != nil {
		t.Fatal("cannot rejoin with new invitation", err)
	}
}
