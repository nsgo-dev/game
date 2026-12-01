package gameserver

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/nsgo-dev/game/pkg/online/netplay"
)

// DefaultIdleTimeout is how long a room may stay empty before Host stops its match when IdleTimeout is zero.
const DefaultIdleTimeout = 2 * time.Minute

// defaultHostStep is how often Host drains the transport and checks room lifecycles when the caller gives no interval.
const defaultHostStep = 5 * time.Millisecond

// Transport is one netplay server transport a Host drives: the messaging interface plus the peer lifecycle events and the Kick that ends one session.
type Transport interface {
	netplay.Transport
	NextEvent() (netplay.PeerEvent, bool)
	Kick(netplay.PeerID, string) error
}

// Host runs one server: it drains peer events and packets in the order the server needs, enforces per-peer limits, routes accepted packets within rooms, and runs one match per room that is running. It is the single entry point a room-based game needs instead of ordering NextEvent, Recv, Guard.Check, Room.Deliver and Runner.Start itself.
type Host struct {
	// Transport is the server transport to drive, such as a *netplay.WebSocketServer or *netplay.UDPServer.
	Transport Transport
	// Guard enforces per-peer limits before a packet reaches a room; nil accepts everything.
	Guard *Guard
	// Rooms owns membership and room lifecycle.
	Rooms *Rooms
	// Runner steps the matches the rooms start.
	Runner *Runner
	// NewMatch builds the match a room runs when it enters RoomRunning. Returning nil leaves the room running without a simulation; nil starts no match at all.
	NewMatch func(room *Room) *Match
	// IdleTimeout stops a room's match once the room has held no members for this long; 0 uses DefaultIdleTimeout.
	IdleTimeout time.Duration
	// Route, when set, decides where an accepted packet goes: a nil return drops it. When nil, the packet is delivered into the room its sender is in.
	Route func(room *Room, packet netplay.Packet) *Room
	// OnEvent, when set, is called for every peer event drained from Transport.NextEvent.
	// For PeerLeft and PeerDropped, Host removes the peer from its rooms and resets Guard before calling OnEvent.
	OnEvent func(netplay.PeerEvent)
	// Now is the clock for idle timeouts; nil uses time.Now.
	Now func() time.Time
	// Step is how often Run drains the transport and checks room lifecycles; 0 uses 5ms.
	Step time.Duration

	mu    sync.Mutex
	rooms map[uint64]*hostedRoom
}

// hostedRoom is one room's match and its stop function, with when it last became empty.
type hostedRoom struct {
	match          *Match
	stop           func()
	emptySince     time.Time
	attemptedEpoch uint64
	// idleStopped keeps an empty running room from starting a replacement
	// match until Room.Start advances its epoch explicitly.
	idleStopped bool
	idleEpoch   uint64
}

// Run starts the runner, then drains the transport and the rooms until ctx is canceled, and returns the runner's error.
func (h *Host) Run(ctx context.Context) error {
	if h == nil || h.Transport == nil || h.Rooms == nil || h.Runner == nil {
		return errors.New("gameserver: Host needs a Transport, Rooms and Runner")
	}
	h.mu.Lock()
	h.rooms = make(map[uint64]*hostedRoom)
	h.mu.Unlock()
	step := h.Step
	if step <= 0 {
		step = defaultHostStep
	}
	runErr := make(chan error, 1)
	go func() { runErr <- h.Runner.Run(ctx) }()
	ticker := time.NewTicker(step)
	defer ticker.Stop()
	defer h.stopAll()
	for {
		select {
		case <-ctx.Done():
			return <-runErr
		case err := <-runErr:
			return err
		case <-ticker.C:
			h.drain()
			h.lifecycle()
		}
	}
}

// drain applies the server's event order: peer events, then packets through the guard and the router.
func (h *Host) drain() {
	for ev, ok := h.Transport.NextEvent(); ok; ev, ok = h.Transport.NextEvent() {
		switch ev.Kind {
		case netplay.PeerLeft, netplay.PeerDropped:
			h.leaveEveryRoom(ev.Peer)
			if h.Guard != nil {
				h.Guard.Reset(ev.Peer)
			}
		}
		if h.OnEvent != nil {
			h.OnEvent(ev)
		}
	}
	for packet, ok := h.Transport.Recv(); ok; packet, ok = h.Transport.Recv() {
		if h.Guard != nil {
			action, err := h.Guard.Check(packet.From, packet)
			if action == GuardDisconnect {
				_ = h.Transport.Kick(packet.From, err.Error())
				h.leaveEveryRoom(packet.From)
				h.Guard.Reset(packet.From)
				continue
			}
			if action != GuardAllow {
				continue
			}
		}
		room := h.roomOf(packet.From)
		if h.Route != nil {
			room = h.Route(room, packet)
		}
		if room == nil {
			continue
		}
		_ = room.Deliver(packet.From, packet)
	}
	h.Rooms.Tick()
}

// lifecycle starts a match for every room that entered RoomRunning and stops it once the room leaves it, closes, or stays empty past IdleTimeout.
func (h *Host) lifecycle() {
	now := h.now()
	listed := h.Rooms.List()
	seen := make(map[uint64]struct{}, len(listed))
	for _, info := range listed {
		seen[info.ID] = struct{}{}
		h.mu.Lock()
		hosted := h.rooms[info.ID]
		h.mu.Unlock()
		switch {
		case info.State == RoomRunning && hosted != nil && hosted.idleStopped && hosted.idleEpoch == info.Epoch:
			continue
		case info.State == RoomRunning && (hosted == nil || (hosted.match == nil && hosted.attemptedEpoch != info.Epoch)):
			// Runner.Run initializes asynchronously. Do not call Start until it is accepting runtime matches; otherwise Start is a documented no-op and this host would incorrectly mark the room as hosted forever.
			if !h.Runner.isRunning() {
				continue
			}
			if hosted != nil && hosted.idleStopped {
				h.mu.Lock()
				hosted.idleStopped = false
				h.mu.Unlock()
			}
			if err := h.start(info.ID); err != nil {
				continue
			}
			hosted = h.hosted(info.ID)
		case info.State != RoomRunning && hosted != nil:
			h.stop(info.ID)
			continue
		}
		if hosted == nil {
			continue
		}
		if info.Members == 0 {
			if hosted.emptySince.IsZero() {
				hosted.emptySince = now
			} else if now.Sub(hosted.emptySince) >= h.idleTimeout() {
				h.stopIdle(info.ID, info.Epoch)
			}
			continue
		}
		hosted.emptySince = time.Time{}
	}
	h.mu.Lock()
	var closed []uint64
	for id := range h.rooms {
		if _, ok := seen[id]; !ok {
			closed = append(closed, id)
		}
	}
	h.mu.Unlock()
	for _, id := range closed {
		h.stop(id)
	}
}

// start builds and runs the room's match, leaving the room running without one when NewMatch returns nil.
func (h *Host) start(id uint64) error {
	room, ok := h.Rooms.Get(id)
	if !ok || room == nil {
		return fmt.Errorf("gameserver: room %d is gone", id)
	}
	if h.NewMatch == nil {
		return nil
	}
	epoch := room.Epoch()
	h.mu.Lock()
	hosted := h.rooms[id]
	if hosted == nil {
		hosted = &hostedRoom{}
		h.rooms[id] = hosted
	}
	hosted.attemptedEpoch = epoch
	h.mu.Unlock()
	match := h.NewMatch(room)
	if match == nil {
		return nil
	}
	// The room may have ended or advanced to another epoch while NewMatch
	// built the simulation. Keep the room lock across the state check and
	// Runner.Start so an external End or Start cannot leave a stale match
	// attached to the new epoch.
	room.mu.Lock()
	if room.closed || room.state != RoomRunning || room.epoch != epoch {
		room.mu.Unlock()
		return nil
	}
	stop := h.Runner.Start(match)
	h.mu.Lock()
	hosted = h.rooms[id]
	hosted.match = match
	hosted.stop = stop
	h.mu.Unlock()
	room.mu.Unlock()
	return nil
}

// stop ends the room's match and waits for its current tick to finish.
func (h *Host) stop(id uint64) {
	h.mu.Lock()
	hosted := h.rooms[id]
	delete(h.rooms, id)
	h.mu.Unlock()
	if hosted != nil && hosted.stop != nil {
		hosted.stop()
	}
}

// stopIdle ends a match while leaving its room epoch marked as idle-stopped.
// A later explicit Room.Start advances the epoch and allows a new match.
func (h *Host) stopIdle(id uint64, epoch uint64) {
	h.mu.Lock()
	hosted := h.rooms[id]
	var stop func()
	if hosted != nil {
		stop = hosted.stop
		hosted.match = nil
		hosted.stop = nil
		hosted.idleStopped = true
		hosted.idleEpoch = epoch
	}
	h.mu.Unlock()
	if stop != nil {
		stop()
	}
}

// stopAll ends every hosted match when the host itself stops.
func (h *Host) stopAll() {
	h.mu.Lock()
	rooms := h.rooms
	h.rooms = make(map[uint64]*hostedRoom)
	h.mu.Unlock()
	for _, hosted := range rooms {
		if hosted.stop != nil {
			hosted.stop()
		}
	}
}

func (h *Host) hosted(id uint64) *hostedRoom {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.rooms[id]
}

// roomOf returns the room peer is a member of, or nil.
func (h *Host) roomOf(peer netplay.PeerID) *Room {
	for _, info := range h.Rooms.List() {
		room, ok := h.Rooms.Get(info.ID)
		if !ok || room == nil {
			continue
		}
		for _, member := range room.Members() {
			if member == peer {
				return room
			}
		}
	}
	return nil
}

// leaveEveryRoom removes peer from every open room, as a server must whether the game joined it to one or not.
func (h *Host) leaveEveryRoom(peer netplay.PeerID) {
	for _, info := range h.Rooms.List() {
		h.Rooms.Leave(info.ID, peer)
	}
}

func (h *Host) idleTimeout() time.Duration {
	if h.IdleTimeout > 0 {
		return h.IdleTimeout
	}
	return DefaultIdleTimeout
}

func (h *Host) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}
