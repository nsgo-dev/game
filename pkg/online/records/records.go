// Package records is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package records provides a server-authoritative, versioned JSON record core.
package records

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"sync"
	"time"
)

// ErrChanged is returned by Apply when an expected version does not match the stored record.
var ErrChanged = errors.New("records: version conflict")

// ErrNotFound is returned by Get when there is no record.
var ErrNotFound = errors.New("records: not found")

// ErrPermission is returned by Get when the reader may not read the record.
var ErrPermission = errors.New("records: permission denied")

// ErrInvalid is returned by Apply for a transaction with a record that has no owner, collection or key, a value that is not JSON, or a record named twice.
var ErrInvalid = errors.New("records: invalid transaction")

// Server is the reader name of server code, which reads every record whatever its permission.
const Server = ""

// Permission is who may read a record: server code always may, and Read adds its owner (OwnerRead) or anyone (PublicRead).
type Permission uint8

const (
	// Private records are read only by server code.
	Private Permission = iota
	// OwnerRead records are read by their owner and by server code.
	OwnerRead
	// PublicRead records are read by anyone.
	PublicRead
)

// AnyVersion as an expected version matches whatever is stored, including no record.
const AnyVersion int64 = -1

// Record is one JSON value stored under an owner, a collection and a key, with the version the store assigns on each write, its read and write permissions and the time it was last written. Apply is server code and does not check Write; a player-facing service checks it before applying a player's write.
type Record struct {
	Owner, Collection, Key string
	Value                  json.RawMessage
	Version                int64
	Read, Write            Permission
	Updated                time.Time
}

// Put writes Record when the stored record's version is Expected, when Expected is 0 and there is no stored record, or whatever is stored when Expected is AnyVersion.
type Put struct {
	Record   Record
	Expected int64
}

// Delete removes the record at the owner, collection and key when its version is Expected; an Expected of 0 requires that there be no record, and AnyVersion removes whatever is stored.
type Delete struct {
	Owner, Collection, Key string
	Expected               int64
}

// Tx is writes and deletions applied together or not at all.
type Tx struct {
	Puts    []Put
	Deletes []Delete
}

// Store is an in-memory, server-authoritative record store with optimistic concurrency. It is safe for concurrent use.
type Store struct {
	mu   sync.RWMutex
	data map[string]Record
	now  func() time.Time
}

// New returns an empty store that reads the time from now (time.Now when nil).
func New(now func() time.Time) *Store { return &Store{data: map[string]Record{}, now: now} }
func (s *Store) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}
func id(o, c, k string) string { return o + "\x00" + c + "\x00" + k }

// Get returns the record of owner o, collection c and key k as reader sees it: ErrNotFound when there is none and ErrPermission when reader may not read it (see Permission; reader Server reads every record).
func (s *Store) Get(ctx context.Context, o, c, k, reader string) (Record, error) {
	if e := ctx.Err(); e != nil {
		return Record{}, e
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.data[id(o, c, k)]
	if !ok {
		return Record{}, ErrNotFound
	}
	if !readable(r, reader) {
		return Record{}, ErrPermission
	}
	r.Value = append(json.RawMessage(nil), r.Value...)
	return r, nil
}

func readable(r Record, reader string) bool {
	switch {
	case reader == Server, r.Read == PublicRead:
		return true
	case r.Read == OwnerRead:
		return reader == r.Owner
	}
	return false
}

func matches(cur Record, ok bool, expected int64) bool {
	switch {
	case expected == AnyVersion:
		return true
	case expected == 0:
		return !ok
	case expected > 0:
		return ok && cur.Version == expected
	}
	return false
}

// Apply applies tx's puts and deletes at once, or none of them: ErrInvalid for a malformed transaction and ErrChanged when any expected version does not match. Each put's version becomes the stored version plus 1, or 1 for a new record. A record may appear only once in a transaction, as one put or one delete.
func (s *Store) Apply(ctx context.Context, tx Tx) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	seen := make(map[string]bool, len(tx.Puts)+len(tx.Deletes))
	named := func(o, c, k string) bool {
		key := id(o, c, k)
		if o == "" || c == "" || k == "" || seen[key] {
			return false
		}
		seen[key] = true
		return true
	}
	for _, p := range tx.Puts {
		r := p.Record
		if !named(r.Owner, r.Collection, r.Key) || !json.Valid(r.Value) || p.Expected < AnyVersion {
			return ErrInvalid
		}
	}
	for _, d := range tx.Deletes {
		if !named(d.Owner, d.Collection, d.Key) || d.Expected < AnyVersion {
			return ErrInvalid
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range tx.Puts {
		cur, ok := s.data[id(p.Record.Owner, p.Record.Collection, p.Record.Key)]
		if !matches(cur, ok, p.Expected) {
			return ErrChanged
		}
	}
	for _, d := range tx.Deletes {
		cur, ok := s.data[id(d.Owner, d.Collection, d.Key)]
		if !matches(cur, ok, d.Expected) {
			return ErrChanged
		}
	}
	for _, p := range tx.Puts {
		r := p.Record
		if cur, ok := s.data[id(r.Owner, r.Collection, r.Key)]; ok {
			r.Version = cur.Version + 1
		} else {
			r.Version = 1
		}
		r.Updated = s.clock()
		r.Value = append(json.RawMessage(nil), r.Value...)
		s.data[id(r.Owner, r.Collection, r.Key)] = r
	}
	for _, d := range tx.Deletes {
		delete(s.data, id(d.Owner, d.Collection, d.Key))
	}
	return nil
}

// List returns the records of owner o in collection c that reader may read (see Get), sorted by key.
func (s *Store) List(ctx context.Context, o, c, reader string) []Record {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []Record{}
	for _, r := range s.data {
		if r.Owner == o && r.Collection == c && readable(r, reader) {
			r.Value = append(json.RawMessage(nil), r.Value...)
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}
