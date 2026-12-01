package analytics

import (
	"context"
	"maps"
	"sync"
	"time"
)

// Sink persists validated analytics records and per-account custom properties.
// Implementations must be safe for concurrent use.
type Sink interface {
	// WriteEvents stores records, dropping duplicates whose (Install, Seq) pair
	// (when Install != "" and Seq > 0) has already been persisted. It returns the
	// count of newly accepted records.
	WriteEvents(ctx context.Context, records []Record) (accepted int, err error)
	// UpdateProfile merges props into account's custom properties and updates
	// FirstSeen (earliest observed time) and LastSeen (latest observed time).
	UpdateProfile(ctx context.Context, account string, seenAt time.Time, props map[string]any) (AccountProfile, error)
	// Profile returns the stored AccountProfile for account, or ErrProfileNotFound.
	Profile(ctx context.Context, account string) (AccountProfile, error)
}

type dedupKey struct {
	install string
	seq     uint64
}

// MemorySink is an in-memory Sink suitable for tests and ephemeral collectors.
type MemorySink struct {
	mu       sync.Mutex
	records  []Record
	seen     map[dedupKey]struct{}
	profiles map[string]AccountProfile
}

var _ Sink = (*MemorySink)(nil)

// NewMemorySink returns an empty MemorySink.
func NewMemorySink() *MemorySink {
	return &MemorySink{
		seen:     make(map[dedupKey]struct{}),
		profiles: make(map[string]AccountProfile),
	}
}

// WriteEvents appends non-duplicate records into memory.
func (m *MemorySink) WriteEvents(ctx context.Context, records []Record) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	accepted := 0
	for _, r := range records {
		if r.Install != "" && r.Seq > 0 {
			k := dedupKey{install: r.Install, seq: r.Seq}
			if _, dup := m.seen[k]; dup {
				continue
			}
			m.seen[k] = struct{}{}
		}
		cp := r
		cp.Properties = cloneScalarMap(r.Properties)
		m.records = append(m.records, cp)
		accepted++
	}
	return accepted, nil
}

// UpdateProfile upserts account's first-seen, last-seen and merged scalar properties.
func (m *MemorySink) UpdateProfile(ctx context.Context, account string, seenAt time.Time, props map[string]any) (AccountProfile, error) {
	if err := ctx.Err(); err != nil {
		return AccountProfile{}, err
	}
	if account == "" {
		return AccountProfile{}, ErrInvalidAccount
	}
	seenAt = seenAt.UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.profiles[account]
	if !ok {
		p = AccountProfile{
			Account:    account,
			FirstSeen:  seenAt,
			LastSeen:   seenAt,
			Properties: cloneScalarMap(props),
		}
	} else {
		if seenAt.Before(p.FirstSeen) {
			p.FirstSeen = seenAt
		}
		if seenAt.After(p.LastSeen) {
			p.LastSeen = seenAt
		}
		if len(props) > 0 {
			if p.Properties == nil {
				p.Properties = make(map[string]any, len(props))
			}
			maps.Copy(p.Properties, props)
		}
	}
	m.profiles[account] = p
	return AccountProfile{
		Account:    p.Account,
		FirstSeen:  p.FirstSeen,
		LastSeen:   p.LastSeen,
		Properties: cloneScalarMap(p.Properties),
	}, nil
}

// Profile returns the stored AccountProfile for account, or ErrProfileNotFound.
func (m *MemorySink) Profile(ctx context.Context, account string) (AccountProfile, error) {
	if err := ctx.Err(); err != nil {
		return AccountProfile{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.profiles[account]
	if !ok {
		return AccountProfile{}, ErrProfileNotFound
	}
	return AccountProfile{
		Account:    p.Account,
		FirstSeen:  p.FirstSeen,
		LastSeen:   p.LastSeen,
		Properties: cloneScalarMap(p.Properties),
	}, nil
}

// Records returns a defensive copy of all persisted records in ingestion order.
func (m *MemorySink) Records() []Record {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Record, len(m.records))
	for i, r := range m.records {
		cp := r
		cp.Properties = cloneScalarMap(r.Properties)
		out[i] = cp
	}
	return out
}
