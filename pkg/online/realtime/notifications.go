// Package realtime is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package realtime provides an in-memory notification core for a game service: notifications to accounts, delivered to the subscribers of online accounts and kept per account when persistent.
package realtime

import (
	"encoding/json"
	"errors"
	"sort"
	"sync"
	"time"
)

// ErrNotFound is returned by Delete for a notification the account does not have.
var ErrNotFound = errors.New("realtime: notification not found")

// Notification is one message to an account: its ID (assigned by Notify), recipient, code, subject and sender, its JSON content, whether it is kept for History, and when it was created.
type Notification struct {
	ID         uint64          `json:"id"`
	To         string          `json:"to"`
	Code       string          `json:"code"`
	Subject    string          `json:"subject,omitempty"`
	Sender     string          `json:"sender,omitempty"`
	Content    json.RawMessage `json:"content,omitempty"`
	Persistent bool            `json:"persistent,omitempty"`
	Created    time.Time       `json:"created"`
}

// Store delivers notifications to online accounts' subscribers and keeps the persistent ones per account in memory. It is safe for concurrent use.
type Store struct {
	mu          sync.Mutex
	next        uint64
	online      map[string]bool
	persistent  map[string][]Notification
	subscribers map[string][]chan Notification
}

// NewStore returns an empty store with every account offline.
func NewStore() *Store {
	return &Store{online: make(map[string]bool), persistent: make(map[string][]Notification), subscribers: make(map[string][]chan Notification)}
}

// SetOnline marks account online or offline; only an online account's subscribers receive notifications as they are sent.
func (s *Store) SetOnline(account string, online bool) {
	s.mu.Lock()
	s.online[account] = online
	s.mu.Unlock()
}

// Notify assigns n the next ID and a creation time when it has none, keeps it when it is persistent, and sends it to the recipient's subscribers when the recipient is online, skipping a subscriber whose buffer is full. A notification without a recipient or code, with a code or sender over 128 bytes, a subject over 256 bytes, or content over 1 MiB or not valid JSON is refused; Notify keeps its own copy of the content.
func (s *Store) Notify(n Notification) (Notification, error) {
	if s == nil || n.To == "" || n.Code == "" || len(n.Code) > 128 || len(n.Subject) > 256 || len(n.Sender) > 128 || len(n.Content) > 1<<20 || (len(n.Content) > 0 && !json.Valid(n.Content)) {
		return Notification{}, errors.New("realtime: invalid notification")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next++
	n.ID = s.next
	n.Content = append(json.RawMessage(nil), n.Content...)
	if n.Created.IsZero() {
		n.Created = time.Now().UTC()
	}
	if n.Persistent {
		s.persistent[n.To] = append(s.persistent[n.To], n)
	}
	if s.online[n.To] {
		for _, ch := range s.subscribers[n.To] {
			select {
			case ch <- n:
			default:
			}
		}
	}
	return n, nil
}

// History returns account's persistent notifications, newest first: those with an ID below before (all when before is 0), at most limit of them (all when limit is 0).
func (s *Store) History(account string, before uint64, limit int) []Notification {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := append([]Notification(nil), s.persistent[account]...)
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID > rows[j].ID })
	out := rows[:0]
	for _, n := range rows {
		if before > 0 && n.ID >= before {
			continue
		}
		if limit > 0 && len(out) >= limit {
			break
		}
		out = append(out, n)
	}
	return out
}

// Delete removes account's persistent notification id, or returns ErrNotFound.
func (s *Store) Delete(account string, id uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := s.persistent[account]
	for i, n := range rows {
		if n.ID == id {
			s.persistent[account] = append(rows[:i], rows[i+1:]...)
			return nil
		}
	}
	return ErrNotFound
}

// Subscribe returns a channel receiving account's notifications while the account is online, buffering buffer of them (16 when zero), and a function that unsubscribes and closes the channel.
func (s *Store) Subscribe(account string, buffer int) (<-chan Notification, func()) {
	if buffer <= 0 {
		buffer = 16
	}
	ch := make(chan Notification, buffer)
	s.mu.Lock()
	s.subscribers[account] = append(s.subscribers[account], ch)
	s.mu.Unlock()
	var once sync.Once
	return ch, func() {
		once.Do(func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			for i, c := range s.subscribers[account] {
				if c == ch {
					s.subscribers[account] = append(s.subscribers[account][:i], s.subscribers[account][i+1:]...)
					break
				}
			}
			close(ch)
		})
	}
}
