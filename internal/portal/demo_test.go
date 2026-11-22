package portal

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestDemoStartsUninvitedAndPairsOnlyManager(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "portal.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	key := filepath.Join(dir, "collector-key.txt")
	if err = s.SeedDemoAccounts(ctx, dir, key); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "demo-accounts.json"))
	if err != nil {
		t.Fatal(err)
	}
	var accounts []struct{ Name, Email, Password string }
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
	if manager.Name != "John Manager" || tech.Name != "Bob IT" {
		t.Fatal("incorrect demo identities")
	}
	var count int
	if err = s.db.QueryRow(`SELECT count(*) FROM portal_members WHERE role='investigator'`).Scan(&count); err != nil || count != 0 {
		t.Fatal("technician has access before invitation", err)
	}
	var ws string
	if err = s.db.QueryRow(`SELECT workspace FROM portal_collectors`).Scan(&ws); err != nil {
		t.Fatal(err)
	}
	if role, err := s.Role(ctx, manager.ID, ws); err != nil || role != "owner" {
		t.Fatal("manager not paired")
	}
	if _, err = s.Role(ctx, tech.ID, ws); err == nil {
		t.Fatal("technician can see clinic before invitation")
	}
	before, err := os.ReadFile(key)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SeedDemoAccounts(ctx, dir, key); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(key)
	if err != nil || string(before) != string(after) {
		t.Fatal("restart rotated collector")
	}
	invite, err := s.Invite(ctx, ws, tech.Email)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Accept(ctx, tech, invite); err != nil {
		t.Fatal(err)
	}
	if role, err := s.Role(ctx, tech.ID, ws); err != nil || role != "investigator" {
		t.Fatal("invitation did not grant clinic access")
	}
}

func TestSharedDemoServerSeedsAccountsWithoutCapturingOrPairing(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "portal.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.SeedDemoAccounts(context.Background(), dir, ""); err != nil {
		t.Fatal(err)
	}
	if err = s.collectorSchema(); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = s.db.QueryRow(`SELECT count(*) FROM portal_collectors`).Scan(&count); err != nil || count != 0 {
		t.Fatal("server paired a local collector", err)
	}
	if err = s.db.QueryRow(`SELECT count(*) FROM portal_users`).Scan(&count); err != nil || count != 2 {
		t.Fatal("demo identities missing", err)
	}
}

func TestDemoSeederRefusesExistingRealAccounts(t *testing.T) {
	s := openTest(t)
	registerTest(t, s, "real@example.test")
	dir := t.TempDir()
	if err := s.SeedDemoAccounts(context.Background(), dir, filepath.Join(dir, "key")); err == nil {
		t.Fatal("demo seeding accepted non-demo database")
	}
}
