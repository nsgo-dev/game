package social

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"
)

// EdgeState is the relation of an account to another, as the first account sees it.
type EdgeState string

const (
	// StateFriend means both accounts have accepted a mutual friendship.
	StateFriend EdgeState = "friend"
	// StateInviteSent means Account has sent a pending friend invitation to Other.
	StateInviteSent EdgeState = "invite_sent"
	// StateInviteReceived means Other has sent a pending friend invitation to Account.
	StateInviteReceived EdgeState = "invite_received"
	// StateBlocked means Account blocks Other.
	StateBlocked EdgeState = "blocked"
)

// Valid reports whether s is one of the defined EdgeState values.
func (s EdgeState) Valid() bool {
	switch s {
	case StateFriend, StateInviteSent, StateInviteReceived, StateBlocked:
		return true
	default:
		return false
	}
}

// Edge is Account's relation to Other and when it last changed. StateBlocked means Account blocks Other.
type Edge struct {
	Account string    `json:"account"`
	Other   string    `json:"other"`
	State   EdgeState `json:"state"`
	Updated time.Time `json:"updated"`
}

// ErrBlocked is returned for a friend request between accounts when either blocks the other.
var ErrBlocked = errors.New("social: account blocked")

// ErrLimit is returned when a friend request would pass MaxFriends or MaxPendingInvites.
var ErrLimit = errors.New("social: friend limit")

// Graph keeps the friend, invitation and block relations between accounts in memory. MaxFriends (100 from NewGraph) caps an account's friends; MaxPendingInvites is the cap on its pending invitations (50 from NewGraph). It is safe for concurrent use.
type Graph struct {
	mu                sync.Mutex
	edges             map[string]map[string]Edge
	MaxFriends        int
	MaxPendingInvites int
}

// NewGraph returns an empty graph with the default limits.
func NewGraph() *Graph {
	return &Graph{edges: map[string]map[string]Edge{}, MaxFriends: 100, MaxPendingInvites: 50}
}

// AddFriend invites b on a's behalf, or makes them friends when b has already invited a; adding a friend or an invitee again changes nothing. It returns ErrBlocked when either blocks the other, and ErrLimit when a has MaxPendingInvites pending invitations (when positive) or when a or b would pass MaxFriends friends.
func (g *Graph) AddFriend(a, b string) error {
	if a == "" || b == "" || a == b {
		return errors.New("social: invalid accounts")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.edges[a][b].State == StateBlocked || g.edges[b][a].State == StateBlocked {
		return ErrBlocked
	}
	switch g.edges[a][b].State {
	case StateFriend, StateInviteSent:
		return nil
	case StateInviteReceived:
		if g.count(a, StateFriend) >= g.MaxFriends || g.count(b, StateFriend) >= g.MaxFriends {
			return ErrLimit
		}
		g.set(a, b, StateFriend)
		g.set(b, a, StateFriend)
		return nil
	}
	if g.MaxPendingInvites > 0 && g.count(a, StateInviteSent) >= g.MaxPendingInvites {
		return ErrLimit
	}
	if g.count(a, StateFriend) >= g.MaxFriends {
		return ErrLimit
	}
	g.set(a, b, StateInviteSent)
	g.set(b, a, StateInviteReceived)
	return nil
}

// RemoveFriend cancels a's invitation to b, declines b's invitation to a, or ends their friendship, on both sides, and reports whether there was one. It leaves a block in either direction in place.
func (g *Graph) RemoveFriend(a, b string) bool {
	if g == nil || a == "" || b == "" || a == b {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	switch g.edges[a][b].State {
	case StateFriend, StateInviteSent, StateInviteReceived:
		delete(g.edges[a], b)
		delete(g.edges[b], a)
		return true
	}
	return false
}

// Block makes a block b, replacing any friendship or invitation between them; a block b already holds on a stays. Empty or equal accounts are ignored.
func (g *Graph) Block(a, b string) {
	if g == nil || a == "" || b == "" || a == b {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.set(a, b, StateBlocked)
	if g.edges[b][a].State != StateBlocked {
		delete(g.edges[b], a)
	}
}

// Unblock lifts a's block on b. It cannot lift a block b holds on a.
func (g *Graph) Unblock(a, b string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.edges[a][b].State == StateBlocked {
		delete(g.edges[a], b)
	}
}

// Friends returns a's relations in state, or all of them when state is empty, sorted by the other account. StateBlocked lists the accounts a blocks.
func (g *Graph) Friends(a string, state EdgeState) []Edge {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := []Edge{}
	for _, e := range g.edges[a] {
		if state == "" || e.State == state {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Other < out[j].Other })
	return out
}

// Blocked reports whether a blocks b or b blocks a.
func (g *Graph) Blocked(a, b string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.edges[a][b].State == StateBlocked || g.edges[b][a].State == StateBlocked
}

// FriendIDs returns up to limit of account's mutual friend IDs (all of them when limit <= 0), sorted ascending. It satisfies the selfhost leaderboard FriendGraph interface directly.
func (g *Graph) FriendIDs(ctx context.Context, account string, limit int) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if g == nil || account == "" {
		return []string{}, nil
	}
	edges := g.Friends(account, StateFriend)
	if limit > 0 && len(edges) > limit {
		edges = edges[:limit]
	}
	out := make([]string, len(edges))
	for i, e := range edges {
		out[i] = e.Other
	}
	return out, nil
}
func (g *Graph) set(a, b string, s EdgeState) {
	if g.edges[a] == nil {
		g.edges[a] = map[string]Edge{}
	}
	g.edges[a][b] = Edge{a, b, s, time.Now().UTC()}
}
func (g *Graph) count(a string, s EdgeState) int {
	n := 0
	for _, e := range g.edges[a] {
		if e.State == s {
			n++
		}
	}
	return n
}
