package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
)

// Cross-process Bus event kinds carried in BusEvent.Kind.
const (
	// BusEventNotification carries a full Notification for local delivery.
	BusEventNotification = "notification"
	// BusEventNotificationRef carries a persistent notification ID to load from
	// the shared Store when the full notification exceeded MaxBusPayloadBytes.
	BusEventNotificationRef = "notification_ref"
	// BusEventStatus carries an online/offline or status-text change for fan-out.
	BusEventStatus = "status"
	// BusEventKick notifies other replicas that a newer session replaced (To, Device).
	BusEventKick = "kick"
)

// BusEvent is one event broadcast between realtime service replicas over a Bus.
type BusEvent struct {
	V              int             `json:"v"`
	Kind           string          `json:"kind"`
	Origin         string          `json:"origin"`
	To             string          `json:"to,omitempty"`
	Device         string          `json:"device,omitempty"`
	SessionID      string          `json:"sessionId,omitempty"`
	Notification   *Notification   `json:"notification,omitempty"`
	NotificationID uint64          `json:"notificationId,omitempty"`
	Status         *StatusEvent    `json:"status,omitempty"`
	Payload        json.RawMessage `json:"payload,omitempty"`
}

// Bus distributes realtime events across service processes. Implementations
// must be safe for concurrent use.
type Bus interface {
	// Publish broadcasts event to every active subscriber on the bus.
	Publish(ctx context.Context, event BusEvent) error
	// Subscribe registers fn to receive published events and returns a cancel
	// function that unsubscribes fn.
	Subscribe(ctx context.Context, fn func(BusEvent)) (cancel func(), err error)
}

// MemoryBus is an in-process Bus suitable for single-process deployments and
// multi-service unit tests. It is safe for concurrent use.
type MemoryBus struct {
	mu     sync.RWMutex
	nextID uint64
	subs   map[uint64]func(BusEvent)
	closed bool
}

var _ Bus = (*MemoryBus)(nil)

// NewMemoryBus returns a new in-process Bus.
func NewMemoryBus() *MemoryBus {
	return &MemoryBus{
		subs: make(map[uint64]func(BusEvent)),
	}
}

// Publish delivers a cloned copy of event to all active subscribers.
func (b *MemoryBus) Publish(ctx context.Context, event BusEvent) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	b.mu.RLock()
	if b.closed {
		b.mu.RUnlock()
		return ErrClosed
	}
	fns := make([]func(BusEvent), 0, len(b.subs))
	for _, fn := range b.subs {
		fns = append(fns, fn)
	}
	b.mu.RUnlock()

	for _, fn := range fns {
		fn(cloneBusEvent(event))
	}
	return nil
}

// Subscribe registers fn to receive published events.
func (b *MemoryBus) Subscribe(ctx context.Context, fn func(BusEvent)) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if fn == nil {
		return nil, errors.New("realtime: nil bus subscriber")
	}
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil, ErrClosed
	}
	b.nextID++
	id := b.nextID
	b.subs[id] = fn
	b.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			b.mu.Lock()
			delete(b.subs, id)
			b.mu.Unlock()
		})
	}, nil
}

// Close stops future Publish and Subscribe calls and clears registered subscribers.
func (b *MemoryBus) Close() error {
	b.mu.Lock()
	b.closed = true
	clear(b.subs)
	b.mu.Unlock()
	return nil
}

func cloneBusEvent(ev BusEvent) BusEvent {
	if ev.Notification != nil {
		cp := CloneNotification(*ev.Notification)
		ev.Notification = &cp
	}
	if ev.Status != nil {
		cp := *ev.Status
		ev.Status = &cp
	}
	if ev.Payload != nil {
		ev.Payload = slices.Clone(ev.Payload)
	}
	return ev
}
