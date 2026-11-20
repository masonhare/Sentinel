package portal

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestEmailedInvitationTargetsOneAccountAndRequiresExplicitAcceptance(t *testing.T) {
	f := emailSetup(t)
	ctx := context.Background()
	tech := registerTest(t, f.s, "technician@example.test")
	f.c.Immediate = false
	if err := f.e.save(ctx, f.ws, f.c); err != nil {
		t.Fatal(err)
	}
	response := request(f.h, logged(t, f.s, f.owner), "POST", "/api/portal/invite", f.ws, map[string]any{"email": tech.Email, "sendEmail": true}, true)
	var result map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || response.Code != 200 || result["emailState"] != "queued" {
		t.Fatal(response.Code, response.Body.String(), err)
	}
	if result["invitationURL"] != "https://portal.example.test/?invite="+result["token"] {
		t.Fatal("invitation used an unreachable owner-local URL")
	}
	if _, err := f.s.Role(ctx, tech.ID, f.ws); err == nil {
		t.Fatal("sending email granted membership")
	}
	preview := request(f.h, browser{}, "POST", "/api/portal/invitation-details", "", map[string]string{"token": result["token"]}, false)
	var details InvitationDetails
	if err := json.Unmarshal(preview.Body.Bytes(), &details); err != nil || preview.Code != 200 || details.Email != tech.Email || details.Role != "investigator" || details.Expires.Sub(f.now) < 48*time.Hour-time.Second || details.Expires.Sub(f.now) > 48*time.Hour {
		t.Fatal("incorrect invitation preview", preview.Code, details, err)
	}
	var sent bool
	f.e.Send = func(_ context.Context, c EmailConfig, _ string, to []string, wire []byte) error {
		sent = true
		if len(to) != 1 || to[0] != tech.Email {
			t.Fatal("invitation used audit/alert recipients", to)
		}
		message, text, _ := emailText(t, wire)
		if !strings.Contains(message.Header.Get("Reply-To"), f.c.ReplyTo) || !strings.Contains(text, "Investigator") || !strings.Contains(text, result["invitationURL"]) || !strings.Contains(text, details.WorkspaceName) {
			t.Fatal("invitation omitted scope, identity or acceptance link", text)
		}
		return nil
	}
	f.e.Tick(ctx)
	if !sent {
		t.Fatal("invitation not submitted")
	}
	wrong := registerTest(t, f.s, "other@example.test")
	if r := request(f.h, logged(t, f.s, wrong), "POST", "/api/portal/accept", "", map[string]string{"token": result["token"]}, true); r.Code != 403 {
		t.Fatal("forwarded invitation accepted by another account")
	}
	if r := request(f.h, logged(t, f.s, tech), "POST", "/api/portal/accept", "", map[string]string{"token": result["token"]}, true); r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	if role, err := f.s.Role(ctx, tech.ID, f.ws); err != nil || role != "investigator" {
		t.Fatal(role, err)
	}
	workspaces, err := f.s.Workspaces(ctx, tech)
	if err != nil || len(workspaces) != 2 || workspaces[0].Role != "owner" {
		t.Fatal("own workspace lost", workspaces, err)
	}
	if _, err = f.s.Invitation(ctx, result["token"]); err == nil {
		t.Fatal("used invitation still active")
	}
	if r := request(f.h, logged(t, f.s, tech), "POST", "/api/portal/invite", f.ws, map[string]any{"email": wrong.Email, "sendEmail": true}, true); r.Code != http.StatusForbidden {
		t.Fatal("investigator sent invitations")
	}
}

func TestQueuedInvitationCancelledAfterRevocationOrExpiry(t *testing.T) {
	for _, mode := range []string{"revoked", "expired"} {
		t.Run(mode, func(t *testing.T) {
			f := emailSetup(t)
			ctx := context.Background()
			token, err := f.s.Invite(ctx, f.ws, "tech@example.test")
			if err != nil {
				t.Fatal(err)
			}
			id, _, err := f.e.queueInvitation(ctx, f.ws, f.owner, "tech@example.test", token)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "revoked" {
				if err = f.s.Revoke(ctx, f.ws, "tech@example.test"); err != nil {
					t.Fatal(err)
				}
			} else {
				f.now = f.now.Add(49 * time.Hour)
			}
			f.e.Send = func(context.Context, EmailConfig, string, []string, []byte) error {
				t.Fatal("invalid invitation sent")
				return nil
			}
			f.e.deliver(ctx)
			var state string
			if err = f.s.db.QueryRow(`SELECT state FROM portal_email_deliveries WHERE id=?`, id).Scan(&state); err != nil || state != "cancelled" {
				t.Fatal(state, err)
			}
		})
	}
}

func TestInvitationCopySurvivesEmailSetupFailureAndLookupDoesNotStartBackend(t *testing.T) {
	s := openTest(t)
	owner := registerTest(t, s, "manager@example.test")
	ws := own(t, s, owner)
	h := New(s, "key", func(string) (Backend, error) {
		t.Fatal("invitation lookup started network backend")
		return Backend{}, nil
	}, http.NotFoundHandler())
	result := request(h, logged(t, s, owner), "POST", "/api/portal/invite", ws, map[string]any{"email": "tech@example.test", "sendEmail": true}, true)
	var value map[string]string
	if err := json.Unmarshal(result.Body.Bytes(), &value); err != nil || value["emailState"] != "not_queued" || value["emailError"] == "" {
		t.Fatal(result.Body.String(), err)
	}
	if _, err := s.Invitation(context.Background(), value["token"]); err != nil {
		t.Fatal("private copy fallback invalid", err)
	}
	preview := request(h, browser{}, "POST", "/api/portal/invitation-details", "", map[string]string{"token": value["token"]}, false)
	if preview.Code != 200 {
		t.Fatal(preview.Code, preview.Body.String())
	}
}
