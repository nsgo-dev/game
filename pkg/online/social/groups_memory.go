package social

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"
)

// MemoryGroupStore is an in-memory GroupStore. Every call runs under one mutex, matching the transactional contract of the SQL stores.
type MemoryGroupStore struct {
	mu        sync.Mutex
	groups    map[string]*Group
	names     map[string]string
	members   map[string]map[string]GroupMember
	byAccount map[string]map[string]struct{}
}

var _ GroupStore = (*MemoryGroupStore)(nil)

// NewMemoryGroupStore returns an empty in-memory GroupStore.
func NewMemoryGroupStore() *MemoryGroupStore {
	return &MemoryGroupStore{
		groups:    map[string]*Group{},
		names:     map[string]string{},
		members:   map[string]map[string]GroupMember{},
		byAccount: map[string]map[string]struct{}{},
	}
}

func copyGroup(g *Group) Group {
	c := *g
	c.Metadata = nil
	if len(g.Metadata) > 0 {
		c.Metadata = slices.Clone(g.Metadata)
	}
	return c
}

// countGroupsLocked counts the groups account belongs to or has requested.
func (s *MemoryGroupStore) countGroupsLocked(account string) int {
	return len(s.byAccount[account])
}

func (s *MemoryGroupStore) setRoleLocked(id, account string, role Role, now time.Time) {
	if role == "" {
		delete(s.members[id], account)
	} else {
		s.members[id][account] = GroupMember{Account: account, Role: role, Updated: normalizeTime(now)}
	}
	if role != "" && role != Banned {
		if s.byAccount[account] == nil {
			s.byAccount[account] = map[string]struct{}{}
		}
		s.byAccount[account][id] = struct{}{}
	} else if set := s.byAccount[account]; set != nil {
		delete(set, id)
		if len(set) == 0 {
			delete(s.byAccount, account)
		}
	}
}

// CreateGroup stores g with owner as its only owner.
func (s *MemoryGroupStore) CreateGroup(_ context.Context, g Group, owner string, maxGroupsPerAccount int) (Group, error) {
	if !ValidGroupID(g.ID) || !validAccount(owner) {
		return Group{}, ErrInvalidGroup
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := GroupNameKey(g.Name)
	if _, taken := s.names[key]; taken {
		return Group{}, ErrGroupNameTaken
	}
	if _, taken := s.groups[g.ID]; taken {
		return Group{}, ErrGroupNameTaken
	}
	if maxGroupsPerAccount > 0 && s.countGroupsLocked(owner) >= maxGroupsPerAccount {
		return Group{}, ErrLimit
	}
	g.Created = normalizeTime(g.Created)
	g.Members = 1
	g.Metadata = slices.Clone(g.Metadata)
	s.groups[g.ID] = &g
	s.names[key] = g.ID
	s.members[g.ID] = map[string]GroupMember{}
	s.setRoleLocked(g.ID, owner, Owner, g.Created)
	return copyGroup(&g), nil
}

// UpdateGroup applies u to group id for one of its owners or admins, or for server code.
func (s *MemoryGroupStore) UpdateGroup(_ context.Context, id, actor string, u GroupUpdate) (Group, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.groups[id]
	if g == nil {
		return Group{}, ErrGroupNotFound
	}
	if actor != "" && s.members[id][actor].Role.rank() < 2 {
		return Group{}, ErrGroupPermission
	}
	next := ApplyGroupUpdate(*g, u)
	oldKey, newKey := GroupNameKey(g.Name), GroupNameKey(next.Name)
	if newKey != oldKey {
		if _, taken := s.names[newKey]; taken {
			return Group{}, ErrGroupNameTaken
		}
		delete(s.names, oldKey)
		s.names[newKey] = id
	}
	next.Metadata = slices.Clone(next.Metadata)
	*g = next
	return copyGroup(g), nil
}

// DeleteGroup removes group id and everything in it for one of its owners, or for server code.
func (s *MemoryGroupStore) DeleteGroup(_ context.Context, id, actor string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.groups[id]
	if g == nil {
		return ErrGroupNotFound
	}
	if actor != "" && s.members[id][actor].Role != Owner {
		return ErrGroupPermission
	}
	for account := range s.members[id] {
		s.setRoleLocked(id, account, "", time.Time{})
	}
	delete(s.members, id)
	delete(s.names, GroupNameKey(g.Name))
	delete(s.groups, id)
	return nil
}

// Group returns group id.
func (s *MemoryGroupStore) Group(_ context.Context, id string) (Group, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.groups[id]
	if g == nil {
		return Group{}, ErrGroupNotFound
	}
	return copyGroup(g), nil
}

// ChangeMember applies ch through DecideMember.
func (s *MemoryGroupStore) ChangeMember(_ context.Context, ch MemberChange, maxGroupsPerAccount int, now time.Time) (Role, Role, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.groups[ch.Group]
	if g == nil {
		return "", "", ErrGroupNotFound
	}
	members := s.members[ch.Group]
	owners := 0
	for _, m := range members {
		if m.Role == Owner {
			owners++
		}
	}
	st := MemberState{
		Open:                g.Open,
		MaxMembers:          g.MaxMembers,
		Members:             g.Members,
		Owners:              owners,
		Target:              members[ch.Target].Role,
		TargetGroups:        s.countGroupsLocked(ch.Target),
		MaxGroupsPerAccount: maxGroupsPerAccount,
	}
	if ch.Actor != "" {
		st.Actor = members[ch.Actor].Role
	}
	role, err := DecideMember(ch, st)
	if err != nil || role == st.Target {
		return st.Target, st.Target, err
	}
	if st.Target.Belongs() {
		g.Members--
	}
	if role.Belongs() {
		g.Members++
	}
	s.setRoleLocked(ch.Group, ch.Target, role, now)
	return st.Target, role, nil
}

// Member returns account's role in group id.
func (s *MemoryGroupStore) Member(_ context.Context, id, account string) (GroupMember, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.members[id][account]
	return m, ok, nil
}

// Members returns a page of group id's accounts holding role.
func (s *MemoryGroupStore) Members(_ context.Context, id string, role Role, cursor string, limit int) (MemberPage, error) {
	if limit < 1 || limit > MaxGroupPageLimit || (role != "" && !role.Valid()) {
		return MemberPage{}, ErrInvalidQuery
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.groups[id] == nil {
		return MemberPage{}, ErrGroupNotFound
	}
	out := []GroupMember{}
	for account, m := range s.members[id] {
		if account <= cursor && cursor != "" {
			continue
		}
		if (role == "" && m.Role.Belongs()) || m.Role == role {
			out = append(out, m)
		}
	}
	slices.SortFunc(out, func(a, b GroupMember) int { return strings.Compare(a.Account, b.Account) })
	page := MemberPage{Members: out}
	if len(out) > limit {
		page.Members = out[:limit]
		page.Next = out[limit-1].Account
	}
	return page, nil
}

// GroupsOf returns the groups account belongs to or has requested.
func (s *MemoryGroupStore) GroupsOf(_ context.Context, account string) ([]Membership, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Membership{}
	for id := range s.byAccount[account] {
		out = append(out, Membership{Group: copyGroup(s.groups[id]), Role: s.members[id][account].Role})
	}
	slices.SortFunc(out, func(a, b Membership) int { return strings.Compare(a.Group.ID, b.Group.ID) })
	return out, nil
}

// ListGroups returns a page of groups matching f ordered by GroupNameKey.
func (s *MemoryGroupStore) ListGroups(_ context.Context, f GroupFilter, cursor string, limit int) (GroupPage, error) {
	if limit < 1 || limit > MaxGroupPageLimit {
		return GroupPage{}, ErrInvalidQuery
	}
	prefix := GroupNameKey(f.NamePrefix)
	s.mu.Lock()
	defer s.mu.Unlock()
	type keyed struct {
		key string
		g   Group
	}
	var hits []keyed
	for key, id := range s.names {
		g := s.groups[id]
		if (cursor != "" && key <= cursor) || !strings.HasPrefix(key, prefix) || !matchGroup(*g, f) {
			continue
		}
		hits = append(hits, keyed{key, copyGroup(g)})
	}
	slices.SortFunc(hits, func(a, b keyed) int { return strings.Compare(a.key, b.key) })
	page := GroupPage{Groups: []Group{}}
	for i, h := range hits {
		if i == limit {
			page.Next = hits[limit-1].key
			break
		}
		page.Groups = append(page.Groups, h.g)
	}
	return page, nil
}

// matchGroup reports whether g matches f's language, open and member count fields; NamePrefix is left to the store's index.
func matchGroup(g Group, f GroupFilter) bool {
	if f.Lang != "" && g.Lang != f.Lang {
		return false
	}
	if f.Open != nil && g.Open != *f.Open {
		return false
	}
	if f.MinMembers > 0 && g.Members < f.MinMembers {
		return false
	}
	if f.MaxMembers > 0 && g.Members > f.MaxMembers {
		return false
	}
	return true
}
