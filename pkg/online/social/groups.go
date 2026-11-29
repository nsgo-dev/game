package social

import (
	"errors"
	"sort"
	"strings"
	"sync"
)

// Errors returned by Groups.
var (
	ErrGroupNotFound   = errors.New("social: group not found")
	ErrGroupPermission = errors.New("social: permission denied")
	ErrGroupBanned     = errors.New("social: account banned")
	ErrGroupFull       = errors.New("social: group full")
)

// Role is an account's standing in a group, from Owner to Banned; Requested is an account waiting for a closed group to accept it.
type Role uint8

const (
	Owner Role = iota + 1
	Admin
	Member
	Requested
	Banned
)

// Group is a named group of accounts with their roles. A closed group puts accounts that join on Requested, and MaxMembers, when positive, caps its size.
type Group struct {
	ID                      uint64
	Name, Description, Lang string
	Open                    bool
	MaxMembers              int
	Members                 map[string]Role
}

// Groups keeps groups in memory. It is safe for concurrent use.
type Groups struct {
	mu     sync.Mutex
	next   uint64
	groups map[uint64]*Group
}

// NewGroups returns an empty set of groups.
func NewGroups() *Groups { return &Groups{groups: make(map[uint64]*Group)} }

// Create makes a group named name with owner as its Owner and returns a copy of it. An empty owner or name is refused.
func (s *Groups) Create(owner, name string, max int, open bool) (*Group, error) {
	if owner == "" || name == "" {
		return nil, errors.New("social: invalid group")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next++
	g := &Group{ID: s.next, Name: name, MaxMembers: max, Open: open, Members: map[string]Role{owner: Owner}}
	s.groups[g.ID] = g
	c := copyGroup(g)
	return &c, nil
}

// Join adds account to group id, as a Member of an open group or Requested in a closed one; an account already in the group, or already Requested, keeps its role. It returns ErrGroupNotFound, ErrGroupBanned for a banned account and ErrGroupFull when an open group has MaxMembers owners, admins and members (requests do not count).
func (s *Groups) Join(id uint64, account string) error {
	if account == "" {
		return errors.New("social: invalid account")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.groups[id]
	if g == nil {
		return ErrGroupNotFound
	}
	switch g.Members[account] {
	case Banned:
		return ErrGroupBanned
	case Owner, Admin, Member, Requested:
		return nil
	}
	if !g.Open {
		g.Members[account] = Requested
		return nil
	}
	if g.MaxMembers > 0 && memberCount(g) >= g.MaxMembers {
		return ErrGroupFull
	}
	g.Members[account] = Member
	return nil
}

func memberCount(g *Group) int {
	n := 0
	for _, r := range g.Members {
		if r == Owner || r == Admin || r == Member {
			n++
		}
	}
	return n
}

func copyGroup(g *Group) Group {
	c := *g
	c.Members = make(map[string]Role, len(g.Members))
	for a, r := range g.Members {
		c.Members[a] = r
	}
	return c
}

// Promote makes target, a Member of group id, an Admin; actor must be its Owner or an Admin. It returns ErrGroupPermission when actor may not promote or target is not a Member (an owner, an admin, a request or an account outside the group), and ErrGroupBanned for a banned target.
func (s *Groups) Promote(id uint64, actor, target string) error {
	return s.setRole(id, actor, target, Admin)
}

// Leave removes account from group id, or withdraws its request. The owner cannot leave its group (ErrGroupPermission), and a banned account stays banned (ErrGroupBanned).
func (s *Groups) Leave(id uint64, account string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.groups[id]
	if g == nil {
		return ErrGroupNotFound
	}
	switch g.Members[account] {
	case Owner:
		return ErrGroupPermission
	case Banned:
		return ErrGroupBanned
	}
	delete(g.Members, account)
	return nil
}
func (s *Groups) setRole(id uint64, actor, target string, role Role) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.groups[id]
	if g == nil {
		return ErrGroupNotFound
	}
	if g.Members[actor] != Owner && g.Members[actor] != Admin {
		return ErrGroupPermission
	}
	switch g.Members[target] {
	case Banned:
		return ErrGroupBanned
	case Member:
	default:
		return ErrGroupPermission
	}
	g.Members[target] = role
	return nil
}

// Search returns copies of the groups whose names start with prefix, ignoring case, in creation order.
func (s *Groups) Search(prefix string) []Group {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Group{}
	for _, g := range s.groups {
		if strings.HasPrefix(strings.ToLower(g.Name), strings.ToLower(prefix)) {
			out = append(out, copyGroup(g))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
