package gameserver

import (
	"errors"
	"sort"
	"sync"
	"time"
)

// ServerInfo describes a game-server process in a directory.
type ServerInfo struct {
	Address  string
	Region   string
	Capacity int
	Rooms    int
	SeenAt   time.Time
}

// Directory tracks live game-server processes and chooses a placement target.
type Directory interface {
	Register(ServerInfo) error
	Heartbeat(address string, seenAt time.Time) error
	Remove(address string)
	List(region string) []ServerInfo
	Place(region string) (ServerInfo, error)
}

// MemoryDirectory is a deterministic in-process Directory for tests and one-process deployments.
type MemoryDirectory struct {
	mu      sync.Mutex
	servers map[string]ServerInfo
	TTL     time.Duration
}

// Register adds or replaces the server at info.Address, stamping it as seen now when SeenAt is zero. A server without an address or with a negative capacity is refused.
func (d *MemoryDirectory) Register(info ServerInfo) error {
	if d == nil || info.Address == "" || info.Capacity < 0 {
		return errors.New("gameserver: invalid server info")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.servers == nil {
		d.servers = make(map[string]ServerInfo)
	}
	if info.SeenAt.IsZero() {
		info.SeenAt = time.Now()
	}
	d.servers[info.Address] = info
	return nil
}

// Heartbeat marks the registered server at address as seen at seenAt, keeping it in the directory for another TTL.
func (d *MemoryDirectory) Heartbeat(address string, seenAt time.Time) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	info, ok := d.servers[address]
	if !ok {
		return errors.New("gameserver: server not registered")
	}
	info.SeenAt = seenAt
	d.servers[address] = info
	return nil
}

// Remove drops the server at address from the directory.
func (d *MemoryDirectory) Remove(address string) {
	if d == nil {
		return
	}
	d.mu.Lock()
	delete(d.servers, address)
	d.mu.Unlock()
}

func (d *MemoryDirectory) live(now time.Time, region string) []ServerInfo {
	cut := d.TTL
	if cut <= 0 {
		cut = 15 * time.Second
	}
	out := make([]ServerInfo, 0, len(d.servers))
	for address, info := range d.servers {
		if !now.Before(info.SeenAt.Add(cut)) {
			delete(d.servers, address)
			continue
		}
		if region == "" || info.Region == region {
			out = append(out, info)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Rooms != out[j].Rooms {
			return out[i].Rooms < out[j].Rooms
		}
		return out[i].Address < out[j].Address
	})
	return out
}

// List returns the servers seen within the TTL (15 seconds when TTL is zero) in region, or in every region when region is empty, fewest rooms first. It forgets the servers that are past the TTL.
func (d *MemoryDirectory) List(region string) []ServerInfo {
	if d == nil {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]ServerInfo(nil), d.live(time.Now(), region)...)
}

// Place returns the live server in region with the fewest rooms that has room for another, or ErrRoomFull when every live server is full.
func (d *MemoryDirectory) Place(region string) (ServerInfo, error) {
	list := d.List(region)
	if len(list) == 0 {
		return ServerInfo{}, errors.New("gameserver: no live server")
	}
	for _, info := range list {
		if info.Rooms < info.Capacity {
			return info, nil
		}
	}
	return ServerInfo{}, ErrRoomFull
}
