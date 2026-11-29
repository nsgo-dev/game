package social

import "errors"

// ErrPartyFull is returned by Join for a party with MaxSize members.
var ErrPartyFull = errors.New("social: party full")

// ErrPartyClosed is returned by Join for a party that is not open.
var ErrPartyClosed = errors.New("social: party closed")

// PartyMember is one member of a party and the order in which it joined.
type PartyMember struct {
	ID     string
	Joined uint64
}

// Party is a group of players who queue and play together: its ID, its leader, whether anyone may join, its size limit, its members, a label and whether it waits on matchmaking.
type Party struct {
	ID, Leader string
	Open       bool
	MaxSize    int
	Members    []PartyMember
	Label      string
	Pending    bool
}

// Parties keeps parties in memory. It is not safe for concurrent use.
type Parties struct {
	next    uint64
	parties map[string]*Party
}

// NewParties returns an empty set of parties.
func NewParties() *Parties { return &Parties{parties: map[string]*Party{}} }

// Create makes a party led by leader, holding at most max players (4 when below 1), and returns a copy of it.
func (p *Parties) Create(leader string, max int, open bool) *Party {
	if max < 1 {
		max = 4
	}
	p.next++
	id := stringID(p.next)
	x := &Party{ID: id, Leader: leader, Open: open, MaxSize: max, Members: []PartyMember{{ID: leader, Joined: p.next}}}
	p.parties[id] = x
	z := clone(x)
	return &z
}

// Join adds member to open party id, cancelling a pending matchmaking state, and returns a copy of the party; joining again changes nothing. It returns ErrPartyClosed for a closed party and ErrPartyFull for a full one.
func (p *Parties) Join(id, member string) (*Party, error) {
	x, ok := p.parties[id]
	if !ok {
		return nil, errors.New("social: unknown party")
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
	p.next++
	x.Members = append(x.Members, PartyMember{ID: member, Joined: p.next})
	z := clone(x)
	return &z, nil
}

// Leave removes member from party id, cancelling a pending matchmaking state, and returns a copy of the party, passing the lead to the earliest remaining member when the leader leaves. The last member to leave disbands the party, and Leave returns nil.
func (p *Parties) Leave(id, member string) *Party {
	x := p.parties[id]
	if x == nil {
		return nil
	}
	for i, m := range x.Members {
		if m.ID == member {
			x.Members = append(x.Members[:i], x.Members[i+1:]...)
			x.Pending = false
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

// SetPending marks party id as waiting on matchmaking or not, and reports whether the party exists.
func (p *Parties) SetPending(id string, pending bool) bool {
	if x := p.parties[id]; x != nil {
		x.Pending = pending
		return true
	}
	return false
}
func clone(x *Party) Party { y := *x; y.Members = append([]PartyMember(nil), x.Members...); return y }
