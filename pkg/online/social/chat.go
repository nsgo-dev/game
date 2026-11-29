package social

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
)

func stringID(n uint64) string {
	const d = "0123456789abcdefghijklmnopqrstuvwxyz"
	s := ""
	for n > 0 {
		s = string(d[n%36]) + s
		n /= 36
	}
	return s
}

// ChannelKind is the kind of a chat channel: a match room, a group or a direct conversation between two accounts.
type ChannelKind string

const (
	RoomChannel  ChannelKind = "room"
	GroupChannel ChannelKind = "group"
	DMChannel    ChannelKind = "dm"
)

// Message is one chat message: its ID in send order, its channel and sender, its JSON content, when it was sent and last edited, and whether it was deleted.
type Message struct {
	ID, Channel, Sender string
	Content             json.RawMessage
	Created, Updated    time.Time
	Deleted             bool
}

// Chat keeps channel members and messages in memory. BeforeSend, when set, may rewrite or refuse a message before it is stored, as a moderation filter; MaxBytes caps a message's content (4096 bytes from NewChat); Retention, when positive, is how long Sweep keeps messages; Now is the clock (time.Now when nil); Blocks, when set, reports whether its first account blocks its second, and refuses a direct message between them in either direction. A group channel takes messages only from the accounts that joined it, and a direct channel only from its two accounts. It is safe for concurrent use.
type Chat struct {
	messages   map[string][]Message
	next       uint64
	BeforeSend func(Message) (Message, error)
	MaxBytes   int
	Retention  time.Duration
	Now        func() time.Time
	Blocks     func(a, b string) bool
	mu         sync.RWMutex
	members    map[string]map[string]struct{}
}

// NewChat returns an empty chat with a 4096-byte message limit and no retention limit.
func NewChat() *Chat {
	return &Chat{messages: map[string][]Message{}, members: map[string]map[string]struct{}{}, MaxBytes: 4096}
}
func (c *Chat) checkContent(v json.RawMessage) error {
	if len(v) > c.MaxBytes {
		return errors.New("social: message too large")
	}
	if len(v) > 0 && !json.Valid(v) {
		return errors.New("social: message content is not JSON")
	}
	return nil
}
func (c *Chat) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// Join adds user to channel ch. Empty names are ignored.
func (c *Chat) Join(ch, user string) {
	if c == nil || ch == "" || user == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.members[ch] == nil {
		c.members[ch] = map[string]struct{}{}
	}
	c.members[ch][user] = struct{}{}
}

// Leave removes user from channel ch.
func (c *Chat) Leave(ch, user string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.members[ch], user)
}

// Members returns the members of channel ch, sorted.
func (c *Chat) Members(ch string) []string {
	if c == nil {
		return nil
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]string, 0, len(c.members[ch]))
	for u := range c.members[ch] {
		out = append(out, u)
	}
	sort.Strings(out)
	return out
}

// Sweep removes the messages sent Retention or longer before now and returns how many it removed; it does nothing without a positive Retention.
func (c *Chat) Sweep(now time.Time) int {
	if c == nil || c.Retention <= 0 {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for ch, xs := range c.messages {
		keep := xs[:0]
		for _, m := range xs {
			if now.Sub(m.Created) >= c.Retention {
				n++
				continue
			}
			keep = append(keep, m)
		}
		c.messages[ch] = keep
	}
	return n
}

// ChannelID returns the ID of the channel of kind k for a and b: "kind:a" when b is empty and "kind:a:b" otherwise, with a direct channel's two accounts sorted so both sides name the same channel.
func ChannelID(k ChannelKind, a, b string) string {
	if k == DMChannel && b < a {
		a, b = b, a
	}
	if b == "" {
		return string(k) + ":" + a
	}
	return string(k) + ":" + a + ":" + b
}

// Send stores content v from sender s in channel ch, after BeforeSend, and returns the message. Content over MaxBytes or not valid JSON is refused, as is a sender who has not joined a group channel, is not one of a direct channel's two accounts, or is blocked from or blocks the other one.
func (c *Chat) Send(ch, s string, v json.RawMessage) (Message, error) {
	if c == nil {
		return Message{}, errors.New("social: nil chat")
	}
	if err := c.checkContent(v); err != nil {
		return Message{}, err
	}
	if kind, rest, ok := strings.Cut(ch, ":"); ok {
		switch ChannelKind(kind) {
		case GroupChannel:
			c.mu.RLock()
			_, member := c.members[ch][s]
			c.mu.RUnlock()
			if !member {
				return Message{}, errors.New("social: sender is not a group member")
			}
		case DMChannel:
			a, b, _ := strings.Cut(rest, ":")
			if s == "" || (s != a && s != b) {
				return Message{}, errors.New("social: sender is not in the direct channel")
			}
			if c.Blocks != nil && (c.Blocks(a, b) || c.Blocks(b, a)) {
				return Message{}, errors.New("social: direct message blocked")
			}
		}
	}
	c.mu.Lock()
	c.next++
	m := Message{ID: stringID(c.next), Channel: ch, Sender: s, Content: append(json.RawMessage(nil), v...), Created: c.now()}
	m.Updated = m.Created
	hook := c.BeforeSend
	c.mu.Unlock()
	if hook != nil {
		var e error
		m, e = hook(m)
		if e != nil {
			return Message{}, e
		}
	}
	c.mu.Lock()
	c.messages[ch] = append(c.messages[ch], m)
	c.mu.Unlock()
	return m, nil
}

// History returns the last limit messages of channel ch (50 when zero), oldest first, including deleted ones.
func (c *Chat) History(ch string, limit int) []Message {
	c.mu.RLock()
	defer c.mu.RUnlock()
	xs := c.messages[ch]
	if limit <= 0 {
		limit = 50
	}
	if len(xs) > limit {
		xs = xs[len(xs)-limit:]
	}
	return append([]Message(nil), xs...)
}

// HistoryBefore returns up to limit messages (50 when zero) sent in channel ch before the message whose ID is before, or the last ones when before is empty or unknown, oldest first.
func (c *Chat) HistoryBefore(ch, before string, limit int) []Message {
	c.mu.RLock()
	defer c.mu.RUnlock()
	xs := c.messages[ch]
	end := len(xs)
	if before != "" {
		for i, m := range xs {
			if m.ID == before {
				end = i
				break
			}
		}
	}
	if limit <= 0 {
		limit = 50
	}
	start := end - limit
	if start < 0 {
		start = 0
	}
	return append([]Message(nil), xs[start:end]...)
}

// Edit replaces the content of message id in channel ch when s sent it and it is not deleted, and reports whether it did. Content over MaxBytes or not valid JSON is refused.
func (c *Chat) Edit(ch, id, s string, v json.RawMessage) bool {
	if c.checkContent(v) != nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.messages[ch] {
		m := &c.messages[ch][i]
		if m.ID == id && m.Sender == s && !m.Deleted {
			m.Content = append(json.RawMessage(nil), v...)
			m.Updated = c.now()
			return true
		}
	}
	return false
}

// Delete marks message id in channel ch deleted when s sent it, keeping its place in the history, and reports whether it did.
func (c *Chat) Delete(ch, id, s string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.messages[ch] {
		m := &c.messages[ch][i]
		if m.ID == id && m.Sender == s && !m.Deleted {
			m.Deleted = true
			m.Updated = c.now()
			return true
		}
	}
	return false
}
