package portal

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestDesktopConsolidatesOwnerCollectionsAndPreservesInvitedAccess(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	owner := registerTest(t, s, "owner@example.test")
	original := own(t, s, owner)
	tech := registerTest(t, s, "tech@example.test")
	techOwn := own(t, s, tech)
	canonical := "live-owner-workspace"
	if _, err := s.db.Exec(`INSERT INTO portal_workspaces VALUES(?,'My network (live)')`, canonical); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO portal_members VALUES(?,?,'owner')`, canonical, owner.ID); err != nil {
		t.Fatal(err)
	}
	invite, err := s.Invite(ctx, original, tech.Email)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Accept(ctx, tech, invite); err != nil {
		t.Fatal(err)
	}
	pending, err := s.Invite(ctx, original, "next@example.test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`CREATE TABLE portal_email_config(workspace TEXT PRIMARY KEY,value TEXT NOT NULL);INSERT INTO portal_email_config VALUES(?,'saved-email-settings')`, original); err != nil {
		t.Fatal(err)
	}
	key, err := s.Pair(ctx, canonical)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "key.txt")
	if err = os.WriteFile(path, []byte(key), 0600); err != nil {
		t.Fatal(err)
	}
	h := New(s, "setup", nil, nil)
	h.DesktopCredentialFile = path
	emailService, err := OpenEmailService(h, filepath.Join(t.TempDir(), "email.key"))
	if err != nil {
		t.Fatal(err)
	}
	h.Email = emailService
	cipher, err := emailService.seal(original, "test-only-smtp-secret")
	if err != nil {
		t.Fatal(err)
	}
	saved := defaultEmail()
	saved.Cipher = cipher
	saved.ManagerName = "Manager settings"
	encoded, _ := json.Marshal(saved)
	if _, err = s.db.Exec(`UPDATE portal_email_config SET value=? WHERE workspace=?`, string(encoded), original); err != nil {
		t.Fatal(err)
	}
	// Repeating an upgrade never creates workspaces or loses memberships.
	for i := 0; i < 2; i++ {
		if err = h.ConsolidateDesktopWorkspaces(ctx); err != nil {
			t.Fatal(err)
		}
	}
	list, err := s.Workspaces(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != canonical || list[0].Name != "My network" {
		t.Fatal("duplicate owner collection", list)
	}
	if len(list[0].PreviousIDs) != 1 || list[0].PreviousIDs[0] != original {
		t.Fatal("old links have no redirect", list)
	}
	if role, err := s.Role(ctx, tech.ID, canonical); err != nil || role != "investigator" {
		t.Fatal("invited technician lost access", role, err)
	}
	if role, err := s.Role(ctx, tech.ID, techOwn); err != nil || role != "owner" {
		t.Fatal("technician's own collection changed", role, err)
	}
	var config string
	if err = s.db.QueryRow(`SELECT value FROM portal_email_config WHERE workspace=?`, canonical).Scan(&config); err != nil || config == "" {
		t.Fatal("email configuration lost", config, err)
	}
	moved, err := emailService.load(ctx, canonical)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := emailService.unseal(canonical, moved.Cipher)
	if err != nil || plain != "test-only-smtp-secret" || moved.ManagerName != "Manager settings" {
		t.Fatal("moved SMTP configuration no longer works")
	}

	next := registerTest(t, s, "next@example.test")
	if err = s.Accept(ctx, next, pending); err != nil {
		t.Fatal("pending invitation lost", err)
	}
	var n int
	s.db.QueryRow(`SELECT count(*) FROM portal_workspaces WHERE id=?`, original).Scan(&n)
	if n != 0 {
		t.Fatal("retired workspace still exists")
	}
}
