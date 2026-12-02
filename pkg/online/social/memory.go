package social

import (
	"context"
	"sort"
	"sync"
	"time"
	"unicode/utf8"
)

// MemoryStore is an in-memory Store safe for concurrent use. Every operation runs atomically under a mutex, matching the transactional contract of sqlstore.Store.
type MemoryStore struct {
	mu           sync.Mutex
	edges        map[string]map[string]Edge
	accountCodes map[string]string
	codeAccounts map[string]string
}

var _ Store = (*MemoryStore)(nil)

// NewMemoryStore returns an empty in-memory Store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		edges:        make(map[string]map[string]Edge),
		accountCodes: make(map[string]string),
		codeAccounts: make(map[string]string),
	}
}

// AddFriend invites other on account's behalf or accepts an existing invitation from other atomically.
func (s *MemoryStore) AddFriend(ctx context.Context, account, other string, limits AddLimits, now time.Time) (AddResult, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := validatePair(account, other); err != nil {
		return "", err
	}
	ts := normalizeTime(now)

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.edges[account][other].State == StateBlocked || s.edges[other][account].State == StateBlocked {
		return "", ErrBlocked
	}
	switch s.edges[account][other].State {
	case StateFriend, StateInviteSent:
		return AddUnchanged, nil
	case StateInviteReceived:
		if limits.MaxFriends > 0 && (s.countLocked(account, StateFriend) >= limits.MaxFriends || s.countLocked(other, StateFriend) >= limits.MaxFriends) {
			return "", ErrLimit
		}
		s.setLocked(account, other, StateFriend, ts)
		s.setLocked(other, account, StateFriend, ts)
		return AddAccepted, nil
	}
	if limits.MaxPendingInvites > 0 && s.countLocked(account, StateInviteSent) >= limits.MaxPendingInvites {
		return "", ErrLimit
	}
	if limits.MaxFriends > 0 && s.countLocked(account, StateFriend) >= limits.MaxFriends {
		return "", ErrLimit
	}
	s.setLocked(account, other, StateInviteSent, ts)
	s.setLocked(other, account, StateInviteReceived, ts)
	return AddInvited, nil
}

// RemoveFriend removes a friendship or pending invitation on both sides atomically without affecting blocks.
func (s *MemoryStore) RemoveFriend(ctx context.Context, account, other string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := validatePair(account, other); err != nil {
		return false, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	switch s.edges[account][other].State {
	case StateFriend, StateInviteSent, StateInviteReceived:
		delete(s.edges[account], other)
		delete(s.edges[other], account)
		return true, nil
	default:
		return false, nil
	}
}

// Block sets account->other to StateBlocked and removes any non-block reverse edge atomically.
func (s *MemoryStore) Block(ctx context.Context, account, other string, now time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validatePair(account, other); err != nil {
		return err
	}
	ts := normalizeTime(now)

	s.mu.Lock()
	defer s.mu.Unlock()

	s.setLocked(account, other, StateBlocked, ts)
	if s.edges[other][account].State != StateBlocked {
		delete(s.edges[other], account)
	}
	return nil
}

// Unblock removes account's block on other without affecting any block other holds on account.
func (s *MemoryStore) Unblock(ctx context.Context, account, other string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := validatePair(account, other); err != nil {
		return false, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.edges[account][other].State == StateBlocked {
		delete(s.edges[account], other)
		return true, nil
	}
	return false, nil
}

// Edge returns account's edge toward other, if any.
func (s *MemoryStore) Edge(ctx context.Context, account, other string) (Edge, bool, error) {
	if err := ctx.Err(); err != nil {
		return Edge{}, false, err
	}
	if err := validatePair(account, other); err != nil {
		return Edge{}, false, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	e, ok := s.edges[account][other]
	return e, ok, nil
}

// Friends returns a cursor-paginated slice of account's edges matching state, ordered by Other ascending.
func (s *MemoryStore) Friends(ctx context.Context, account string, state EdgeState, cursor string, limit int) (EdgePage, error) {
	if err := ctx.Err(); err != nil {
		return EdgePage{}, err
	}
	if !validAccount(account) {
		return EdgePage{}, ErrInvalidAccount
	}
	if state != "" && !state.Valid() {
		return EdgePage{}, ErrInvalidQuery
	}
	if !utf8.ValidString(cursor) {
		return EdgePage{}, ErrInvalidQuery
	}
	if limit < 1 || limit > MaxFriendsPageLimit {
		return EdgePage{}, ErrInvalidQuery
	}

	s.mu.Lock()
	var matches []Edge
	for _, e := range s.edges[account] {
		if state != "" && e.State != state {
			continue
		}
		if cursor != "" && e.Other <= cursor {
			continue
		}
		matches = append(matches, e)
	}
	s.mu.Unlock()

	sort.Slice(matches, func(i, j int) bool { return matches[i].Other < matches[j].Other })
	page := EdgePage{Edges: []Edge{}}
	if len(matches) > limit {
		page.Edges = matches[:limit]
		page.Next = matches[limit-1].Other
	} else {
		page.Edges = append(page.Edges, matches...)
	}
	return page, nil
}

// Blocked reports whether a blocks b or b blocks a.
func (s *MemoryStore) Blocked(ctx context.Context, a, b string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if !validAccount(a) || !validAccount(b) || a == b {
		return false, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	return s.edges[a][b].State == StateBlocked || s.edges[b][a].State == StateBlocked, nil
}

// FriendCode returns account's assigned friend code, or ErrNotFound.
func (s *MemoryStore) FriendCode(ctx context.Context, account string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !validAccount(account) {
		return "", ErrInvalidAccount
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	code, ok := s.accountCodes[account]
	if !ok {
		return "", ErrNotFound
	}
	return code, nil
}

// SetFriendCode atomically assigns code to account if account has none, or returns its existing code.
func (s *MemoryStore) SetFriendCode(ctx context.Context, account, code string, _ time.Time) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !validAccount(account) {
		return "", ErrInvalidAccount
	}
	if code == "" {
		return "", ErrInvalidCode
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if existing, ok := s.accountCodes[account]; ok {
		return existing, nil
	}
	if owner, taken := s.codeAccounts[code]; taken && owner != account {
		return "", ErrTaken
	}
	s.accountCodes[account] = code
	s.codeAccounts[code] = account
	return code, nil
}

// AccountByFriendCode returns the account owning code, or ErrNotFound.
func (s *MemoryStore) AccountByFriendCode(ctx context.Context, code string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if code == "" {
		return "", ErrInvalidCode
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	account, ok := s.codeAccounts[code]
	if !ok {
		return "", ErrNotFound
	}
	return account, nil
}

func (s *MemoryStore) setLocked(account, other string, state EdgeState, ts time.Time) {
	if s.edges[account] == nil {
		s.edges[account] = make(map[string]Edge)
	}
	s.edges[account][other] = Edge{
		Account: account,
		Other:   other,
		State:   state,
		Updated: ts,
	}
}

func (s *MemoryStore) countLocked(account string, state EdgeState) int {
	n := 0
	for _, e := range s.edges[account] {
		if e.State == state {
			n++
		}
	}
	return n
}
