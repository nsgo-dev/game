package accounts

import (
	"errors"
	"sort"
	"sync"
	"time"
)

// ErrSessionExpired reports a device session that was idle for longer than SessionPolicy.IdleTTL or opened longer than SessionPolicy.AbsoluteTTL ago.
var ErrSessionExpired = errors.New("accounts: session expired")

// ErrSessionReuse reports a secret that is neither the session's current secret nor its previous one within the rotation overlap; the session is revoked as stolen.
var ErrSessionReuse = errors.New("accounts: session secret reused")

// SessionPolicy decides how long a device session lasts: it expires after IdleTTL without use and AbsoluteTTL after it opened (zero disables either), and when Rotate is set each refresh replaces its secret, the old secret staying valid for Overlap.
type SessionPolicy struct {
	IdleTTL, AbsoluteTTL time.Duration
	Rotate               bool
	Overlap              time.Duration
}

// DeviceSession is one signed-in device of an account: its IDs and device name, when it opened, was last used and expires, how many times its secret was rotated, and the hash of its current secret.
type DeviceSession struct {
	ID, AccountID, Device      string
	Created, LastUsed, Expires time.Time
	Generation                 uint64
	SecretHash                 string
}

// SessionDirectory keeps the device sessions of accounts under a SessionPolicy, detecting a reused secret after rotation. It is safe for concurrent use.
type SessionDirectory struct {
	mu       sync.Mutex
	policy   SessionPolicy
	now      func() time.Time
	sessions map[string]DeviceSession
	secrets  map[string]string
	overlap  map[string]oldSecret
}
type oldSecret struct {
	hash       string
	until      time.Time
	generation uint64
}

// NewSessionDirectory returns an empty directory applying policy, reading the time from now (time.Now when nil).
func NewSessionDirectory(policy SessionPolicy, now func() time.Time) *SessionDirectory {
	return &SessionDirectory{policy: policy, now: now, sessions: map[string]DeviceSession{}, secrets: map[string]string{}, overlap: map[string]oldSecret{}}
}
func (d *SessionDirectory) clock() time.Time {
	if d.now != nil {
		return d.now()
	}
	return time.Now()
}

// Open records session s with the secret whose hash is secretHash, as generation 1, setting its creation time to now when zero and its expiry from the policy's AbsoluteTTL.
func (d *SessionDirectory) Open(s DeviceSession, secretHash string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if s.Created.IsZero() {
		s.Created = d.clock()
	}
	s.LastUsed = s.Created
	s.Generation = 1
	s.SecretHash = secretHash
	if d.policy.AbsoluteTTL > 0 {
		s.Expires = s.Created.Add(d.policy.AbsoluteTTL)
	}
	d.sessions[s.ID] = s
	d.secrets[s.ID] = secretHash
}

// Check returns session id when secretHash is its current secret, or its previous secret within the rotation overlap, and marks it used. An unknown session is ErrInvalidCredentials, an idle or too old one is removed and ErrSessionExpired, and any other secret revokes the session as stolen and returns ErrSessionReuse.
func (d *SessionDirectory) Check(id, secretHash string) (DeviceSession, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.checkLocked(id, secretHash)
}

func (d *SessionDirectory) checkLocked(id, secretHash string) (DeviceSession, error) {
	s, ok := d.sessions[id]
	if !ok {
		return DeviceSession{}, ErrInvalidCredentials
	}
	now := d.clock()
	if (d.policy.AbsoluteTTL > 0 && now.Sub(s.Created) >= d.policy.AbsoluteTTL) || (d.policy.IdleTTL > 0 && now.Sub(s.LastUsed) >= d.policy.IdleTTL) {
		delete(d.sessions, id)
		delete(d.secrets, id)
		return DeviceSession{}, ErrSessionExpired
	}
	if d.secrets[id] != secretHash {
		if old, ok := d.overlap[id]; ok && now.Before(old.until) && old.hash == secretHash {
			return s, nil
		}
		delete(d.sessions, id)
		delete(d.secrets, id)
		return DeviceSession{}, ErrSessionReuse
	}
	s.LastUsed = now
	d.sessions[id] = s
	return s, nil
}

// Refresh checks session id as Check does and, when the policy rotates secrets, replaces its secret with newSecretHash, keeping the old one valid for the policy's Overlap.
func (d *SessionDirectory) Refresh(id, secretHash, newSecretHash string) (DeviceSession, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	s, e := d.checkLocked(id, secretHash)
	if e != nil {
		return DeviceSession{}, e
	}
	if !d.policy.Rotate {
		return s, nil
	}
	d.overlap[id] = oldSecret{hash: secretHash, until: d.clock().Add(d.policy.Overlap), generation: s.Generation}
	s.Generation++
	s.LastUsed = d.clock()
	s.SecretHash = newSecretHash
	d.sessions[id] = s
	d.secrets[id] = newSecretHash
	return s, nil
}

// List returns the sessions of account, most recently used first.
func (d *SessionDirectory) List(account string) []DeviceSession {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]DeviceSession, 0)
	for _, s := range d.sessions {
		if s.AccountID == account {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastUsed.After(out[j].LastUsed) })
	return out
}

// RevokeAll removes every session of account except the one whose ID is except, and returns how many it removed.
func (d *SessionDirectory) RevokeAll(account, except string) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	n := 0
	for id, s := range d.sessions {
		if s.AccountID == account && id != except {
			delete(d.sessions, id)
			delete(d.secrets, id)
			n++
		}
	}
	return n
}

// Sweep removes the sessions that are idle or too old under the policy and returns how many it removed.
func (d *SessionDirectory) Sweep() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.clock()
	n := 0
	for id, s := range d.sessions {
		if (d.policy.AbsoluteTTL > 0 && now.Sub(s.Created) >= d.policy.AbsoluteTTL) || (d.policy.IdleTTL > 0 && now.Sub(s.LastUsed) >= d.policy.IdleTTL) {
			delete(d.sessions, id)
			delete(d.secrets, id)
			n++
		}
	}
	return n
}
