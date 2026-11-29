package social

import (
	"errors"
	"testing"
)

func TestGroupsRolesAndBans(t *testing.T) {
	s := NewGroups()
	g, _ := s.Create("owner", "Guild", 2, true)
	if err := s.Join(g.ID, "member"); err != nil {
		t.Fatal(err)
	}
	if err := s.Promote(g.ID, "member", "owner"); !errors.Is(err, ErrGroupPermission) {
		t.Fatal("member promoted")
	}
	if err := s.Leave(g.ID, "owner"); !errors.Is(err, ErrGroupPermission) {
		t.Fatal("owner left")
	}
	if len(s.Search("gu")) != 1 {
		t.Fatal("search")
	}
}

func TestGroupsKeepRolesOnRejoinAndProtectTheOwner(t *testing.T) {
	s := NewGroups()
	g, _ := s.Create("owner", "Guild", 0, false)
	if err := s.Join(g.ID, "owner"); err != nil {
		t.Fatal(err)
	}
	if r := s.Search("guild")[0].Members["owner"]; r != Owner {
		t.Fatalf("owner rejoining a closed group became %v", r)
	}
	if err := s.Promote(g.ID, "owner", "outsider"); !errors.Is(err, ErrGroupPermission) {
		t.Fatalf("promoting an outsider = %v", err)
	}
	if err := s.Join(g.ID, "req"); err != nil {
		t.Fatal(err)
	}
	if err := s.Promote(g.ID, "owner", "req"); !errors.Is(err, ErrGroupPermission) {
		t.Fatalf("promoting a request = %v", err)
	}
	open, _ := s.Create("owner", "Open", 0, true)
	_ = s.Join(open.ID, "admin")
	if err := s.Promote(open.ID, "owner", "admin"); err != nil {
		t.Fatal(err)
	}
	if err := s.Promote(open.ID, "admin", "owner"); !errors.Is(err, ErrGroupPermission) {
		t.Fatalf("admin demoting the owner = %v", err)
	}
	if r := s.Search("open")[0].Members["owner"]; r != Owner {
		t.Fatalf("owner became %v", r)
	}
}

func TestGroupsLimitCountsMembersAndBanSurvivesLeave(t *testing.T) {
	s := NewGroups()
	closed, _ := s.Create("owner", "Closed", 1, false)
	if err := s.Join(closed.ID, "req"); err != nil {
		t.Fatalf("request to a group at MaxMembers = %v", err)
	}
	open, _ := s.Create("owner", "Open", 2, true)
	if err := s.Join(open.ID, "a"); err != nil {
		t.Fatal(err)
	}
	if err := s.Join(open.ID, "b"); !errors.Is(err, ErrGroupFull) {
		t.Fatalf("join past MaxMembers = %v", err)
	}
	s.mu.Lock()
	s.groups[open.ID].Members["banned"] = Banned
	s.mu.Unlock()
	if err := s.Leave(open.ID, "banned"); !errors.Is(err, ErrGroupBanned) {
		t.Fatalf("banned leave = %v", err)
	}
	if err := s.Join(open.ID, "banned"); !errors.Is(err, ErrGroupBanned) {
		t.Fatalf("banned account rejoined after leaving: %v", err)
	}
}
