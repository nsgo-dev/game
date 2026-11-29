package social

import (
	"errors"
	"sort"
	"sync"
	"time"
)

// EdgeState is the relation of an account to another, as the first account sees it.
type EdgeState string

const (
	StateFriend         EdgeState = "friend"
	StateInviteSent     EdgeState = "invite_sent"
	StateInviteReceived EdgeState = "invite_received"
	StateBlocked        EdgeState = "blocked"
)

// Edge is Account's relation to Other and when it last changed. StateBlocked means Account blocks Other.
type Edge struct {
	Account, Other string
	State          EdgeState
	Updated        time.Time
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
