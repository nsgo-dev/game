package social

import (
	"errors"
	"slices"
	"sync"
	"unicode/utf8"
)

// Party sentinel errors returned by Parties and PartyService.
var (
	// ErrPartyFull is returned by Join or Accept for a party with MaxSize members.
	ErrPartyFull = errors.New("social: party full")
	// ErrPartyClosed is returned by Parties.Join for a party that is not open.
	ErrPartyClosed = errors.New("social: party closed")
	// ErrPartyNotFound is returned when a party ID does not exist.
	ErrPartyNotFound = errors.New("social: party not found")
	// ErrPartyPermission is returned when a caller lacks permission for a party action.
	ErrPartyPermission = errors.New("social: party permission denied")
	// ErrPartyAlreadyMember is returned when inviting an account that is already in the party.
	ErrPartyAlreadyMember = errors.New("social: already a party member")
	// ErrPartyPending is returned by Queue when a party already has a pending matchmaking ticket.
	ErrPartyPending = errors.New("social: party ticket pending")
	// ErrPartyNotPending is returned when delivering or cancelling a ticket that is no longer pending.
	ErrPartyNotPending = errors.New("social: party ticket not pending")
	// ErrPartyDataTooLarge is returned by SendData when payload exceeds MaxDataBytes.
	ErrPartyDataTooLarge = errors.New("social: party data exceeds limit")
	// ErrMatchmakerNotConfigured is returned by Queue when no Matchmaker is configured.
	ErrMatchmakerNotConfigured = errors.New("social: matchmaker not configured")
	// ErrPartyUnavailable is returned when a remote replica owning a party does not respond.
	ErrPartyUnavailable = errors.New("social: party unavailable")
	// ErrPartyInvalid is returned for invalid party labels, sizes, or requests.
	ErrPartyInvalid = errors.New("social: invalid party input")
)

// PartyMember is one member of a party and the order in which it joined.
type PartyMember struct {
	ID     string `json:"id"`
	Joined uint64 `json:"joined"`
}

// Party is a group of players who queue and play together: its ID, its leader, whether anyone may join, its size limit, its members, a label, pending join requests, and whether it waits on matchmaking.
type Party struct {
	ID       string        `json:"id"`
	Leader   string        `json:"leader"`
	Open     bool          `json:"open"`
	MaxSize  int           `json:"maxSize"`
	Members  []PartyMember `json:"members"`
	Label    string        `json:"label,omitempty"`
	Pending  bool          `json:"pending,omitempty"`
	TicketID uint64        `json:"ticketId,omitempty"`
	Requests []string      `json:"requests,omitempty"`
}

// Parties keeps parties in memory. It is safe for concurrent use.
type Parties struct {
	mu      sync.Mutex
	next    uint64
	parties map[string]*Party
}

// NewParties returns an empty set of parties.
func NewParties() *Parties { return &Parties{parties: map[string]*Party{}} }

// Create makes a party led by leader, holding at most max players (4 when below 1), and returns a copy of it.
func (p *Parties) Create(leader string, max int, open bool) *Party {
	if max < 1 {
		max = DefaultPartyMaxSize
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.next++
	id := stringID(p.next)
	x := &Party{ID: id, Leader: leader, Open: open, MaxSize: max, Members: []PartyMember{{ID: leader, Joined: p.next}}}
	p.parties[id] = x
	z := clone(x)
	return &z
}

// Get returns a copy of party id, or ErrPartyNotFound if it does not exist.
func (p *Parties) Get(id string) (*Party, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	x, ok := p.parties[id]
	if !ok {
		return nil, ErrPartyNotFound
	}
	z := clone(x)
	return &z, nil
}

// Join adds member to open party id, cancelling a pending matchmaking state, and returns a copy of the party; joining again changes nothing. It returns ErrPartyClosed for a closed party and ErrPartyFull for a full one.
func (p *Parties) Join(id, member string) (*Party, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	x, ok := p.parties[id]
	if !ok {
		return nil, ErrPartyNotFound
	}
	for _, m := range x.Members {
		if m.ID == member {
			z := clone(x)
			return &z, nil
		}
	}
	if !x.Open {
		return nil, ErrPartyClosed
	}
	if len(x.Members) >= x.MaxSize {
		return nil, ErrPartyFull
	}
	x.Pending = false
	x.TicketID = 0
	p.next++
	x.Members = append(x.Members, PartyMember{ID: member, Joined: p.next})
	x.Requests = removeString(x.Requests, member)
	z := clone(x)
	return &z, nil
}

// RequestJoin adds member to an open party directly or records a pending join request on a closed party.
func (p *Parties) RequestJoin(id, member string) (*Party, PartyJoinResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	x, ok := p.parties[id]
	if !ok {
		return nil, "", ErrPartyNotFound
	}
	for _, m := range x.Members {
		if m.ID == member {
			z := clone(x)
			return &z, PartyUnchanged, nil
		}
	}
	if x.Open {
		if len(x.Members) >= x.MaxSize {
			return nil, "", ErrPartyFull
		}
		x.Pending = false
		x.TicketID = 0
		p.next++
		x.Members = append(x.Members, PartyMember{ID: member, Joined: p.next})
		x.Requests = removeString(x.Requests, member)
		z := clone(x)
		return &z, PartyJoined, nil
	}
	if slices.Contains(x.Requests, member) {
		z := clone(x)
		return &z, PartyUnchanged, nil
	}
	if len(x.Requests) >= DefaultMaxPartyRequests {
		return nil, "", ErrPartyFull
	}
	x.Requests = append(x.Requests, member)
	z := clone(x)
	return &z, PartyRequested, nil
}

// Accept admits target's pending join request on party id when called by the leader, cancelling any pending matchmaking state.
func (p *Parties) Accept(id, actor, target string) (*Party, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	x, ok := p.parties[id]
	if !ok {
		return nil, ErrPartyNotFound
	}
	if x.Leader != actor {
		return nil, ErrPartyPermission
	}
	for _, m := range x.Members {
		if m.ID == target {
			z := clone(x)
			return &z, nil
		}
	}
	if !slices.Contains(x.Requests, target) {
		return nil, ErrNotFound
	}
	if len(x.Members) >= x.MaxSize {
		return nil, ErrPartyFull
	}
	x.Requests = removeString(x.Requests, target)
	x.Pending = false
	x.TicketID = 0
	p.next++
	x.Members = append(x.Members, PartyMember{ID: target, Joined: p.next})
	z := clone(x)
	return &z, nil
}

// Leave removes member from party id, cancelling a pending matchmaking state, and returns a copy of the party, passing the lead to the earliest remaining member when the leader leaves. The last member to leave disbands the party, and Leave returns nil.
func (p *Parties) Leave(id, member string) *Party {
	p.mu.Lock()
	defer p.mu.Unlock()
	x := p.parties[id]
	if x == nil {
		return nil
	}
	x.Requests = removeString(x.Requests, member)
	for i, m := range x.Members {
		if m.ID == member {
			x.Members = append(x.Members[:i], x.Members[i+1:]...)
			x.Pending = false
			x.TicketID = 0
			break
		}
	}
	if len(x.Members) == 0 {
		delete(p.parties, id)
		return nil
	}
	if x.Leader == member {
		x.Leader = x.Members[0].ID
	}
	z := clone(x)
	return &z
}

// Kick removes target from party id when called by the leader, cancelling any pending matchmaking state.
func (p *Parties) Kick(id, actor, target string) (*Party, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	x, ok := p.parties[id]
	if !ok {
		return nil, ErrPartyNotFound
	}
	if x.Leader != actor || actor == target {
		return nil, ErrPartyPermission
	}
	for i, m := range x.Members {
		if m.ID == target {
			x.Members = append(x.Members[:i], x.Members[i+1:]...)
			x.Pending = false
			x.TicketID = 0
			z := clone(x)
			return &z, nil
		}
	}
	return nil, ErrNotFound
}

// Promote transfers leadership of party id to target when called by the leader.
func (p *Parties) Promote(id, actor, target string) (*Party, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	x, ok := p.parties[id]
	if !ok {
		return nil, ErrPartyNotFound
	}
	if x.Leader != actor {
		return nil, ErrPartyPermission
	}
	for _, m := range x.Members {
		if m.ID == target {
			x.Leader = target
			z := clone(x)
			return &z, nil
		}
	}
	return nil, ErrNotFound
}

// Close disbands party id when called by the leader.
func (p *Parties) Close(id, actor string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	x, ok := p.parties[id]
	if !ok {
		return ErrPartyNotFound
	}
	if x.Leader != actor {
		return ErrPartyPermission
	}
	delete(p.parties, id)
	return nil
}

// SetOpen updates whether party id accepts direct joins when called by the leader.
func (p *Parties) SetOpen(id, actor string, open bool) (*Party, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	x, ok := p.parties[id]
	if !ok {
		return nil, ErrPartyNotFound
	}
	if x.Leader != actor {
		return nil, ErrPartyPermission
	}
	x.Open = open
	z := clone(x)
	return &z, nil
}

// SetLabel updates party id's label when called by the leader.
func (p *Parties) SetLabel(id, actor, label string) (*Party, error) {
	if !validPartyLabel(label) {
		return nil, ErrPartyInvalid
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	x, ok := p.parties[id]
	if !ok {
		return nil, ErrPartyNotFound
	}
	if x.Leader != actor {
		return nil, ErrPartyPermission
	}
	x.Label = label
	z := clone(x)
	return &z, nil
}

// SetPending marks party id as waiting on matchmaking or not, and reports whether the party exists.
func (p *Parties) SetPending(id string, pending bool) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if x := p.parties[id]; x != nil {
		x.Pending = pending
		if !pending {
			x.TicketID = 0
		}
		return true
	}
	return false
}

func clone(x *Party) Party {
	y := *x
	y.Members = slices.Clone(x.Members)
	y.Requests = slices.Clone(x.Requests)
	return y
}

func removeString(list []string, target string) []string {
	for i, s := range list {
		if s == target {
			list = append(list[:i], list[i+1:]...)
			if len(list) == 0 {
				return nil
			}
			return list
		}
	}
	return list
}

func validPartyLabel(label string) bool {
	if len(label) > MaxPartyLabelBytes || !utf8.ValidString(label) {
		return false
	}
	for _, r := range label {
		if r < 0x20 || (r >= 0x7f && r < 0xa0) {
			return false
		}
	}
	return true
}
