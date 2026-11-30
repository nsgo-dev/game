//go:build !js

// Command dedicatedserver runs one fixed-step match in a plain Go process. Build it with `go build ./examples/dedicatedserver`; it needs no NSGo app, window or cgo.
//
//	dedicatedserver init -config server.yaml   # write the default configuration
//	dedicatedserver serve -config server.yaml  # listen, run the match, and serve health
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/nsgo-dev/game/pkg/online/gameserver"
	"github.com/nsgo-dev/game/pkg/online/netplay"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "init":
		err = runInit(os.Args[2:])
	case "serve":
		err = runServeCommand(os.Args[2:])
	case "help", "-h", "--help":
		usage()
		return
	default:
		fmt.Fprintf(os.Stderr, "dedicatedserver: unknown command %q\n", os.Args[1])
		usage()
		os.Exit(2)
	}
	if err != nil {
		log.Fatalf("dedicatedserver: %v", err)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, "usage: dedicatedserver <init|serve> [flags]\n\nRun 'dedicatedserver init -h' or 'dedicatedserver serve -h' for the flags.\n")
}

// runInit writes the default server.yaml to -config, refusing to replace an existing file unless -force is set.
func runInit(args []string) error {
	fs := flag.NewFlagSet("dedicatedserver init", flag.ContinueOnError)
	path := fs.String("config", "server.yaml", "where to write the configuration")
	force := fs.Bool("force", false, "replace an existing file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if _, err := os.Stat(*path); err == nil && !*force {
		return fmt.Errorf("%s already exists; pass -force to replace it", *path)
	}
	cfg := gameserver.DefaultConfig()
	data, err := cfg.Marshal()
	if err != nil {
		return err
	}
	if err := os.WriteFile(*path, data, 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %s\n", *path)
	return nil
}

// runServeCommand reads -config and serves until the process is interrupted.
func runServeCommand(args []string) error {
	fs := flag.NewFlagSet("dedicatedserver serve", flag.ContinueOnError)
	path := fs.String("config", "server.yaml", "where to read the configuration")
	if err := fs.Parse(args); err != nil {
		return err
	}
	data, err := os.ReadFile(*path)
	if err != nil {
		return err
	}
	cfg, err := gameserver.ParseConfig(data)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return serve(ctx, cfg, log.New(os.Stderr, "dedicatedserver: ", 0))
}

// peerTransport is the part of netplay's server transports this command drives.
type peerTransport interface {
	NextEvent() (netplay.PeerEvent, bool)
	Recv() (netplay.Packet, bool)
	Peers() []netplay.PeerID
	Kick(netplay.PeerID, string) error
	Close() error
}

// listener is one transport with its own peers, admission guard and room seats: the WebSocket and UDP servers assign PeerIDs independently, so their guards and room maps cannot be shared.
type listener struct {
	name  string
	srv   peerTransport
	guard *gameserver.Guard
	rooms map[netplay.PeerID]*gameserver.Room
}

// serve starts the listeners, the health endpoint and the match the config describes, and returns when ctx is cancelled.
func serve(ctx context.Context, cfg *gameserver.Config, logger *log.Logger) error {
	policy, _ := cfg.Limits.Policy.GuardPolicy()
	auth := netplay.Auth{GracePeriod: cfg.Auth.GracePeriod, IdleTimeout: cfg.Auth.IdleTimeout, MaxPeers: cfg.Auth.MaxPeers}
	var transports []*listener
	if addr := cfg.Listen.WebSocket.Addr; addr != "" {
		var srv *netplay.WebSocketServer
		var err error
		if cfg.TLS != nil {
			srv, err = netplay.ListenWebSocketTLSFiles(addr, 1, auth, cfg.TLS.CertFile, cfg.TLS.KeyFile, cfg.Listen.WebSocket.Origins)
		} else {
			srv, err = netplay.ListenWebSocket(addr, 1, auth)
		}
		if err != nil {
			return fmt.Errorf("listen websocket on %s: %w", addr, err)
		}
		transports = append(transports, &listener{name: "websocket", srv: srv, guard: guardFor(cfg, policy), rooms: map[netplay.PeerID]*gameserver.Room{}})
	}
	if addr := cfg.Listen.UDP.Addr; addr != "" {
		srv, err := netplay.ListenUDPServer(addr, 1, auth)
		if err != nil {
			return fmt.Errorf("listen udp on %s: %w", addr, err)
		}
		transports = append(transports, &listener{name: "udp", srv: srv, guard: guardFor(cfg, policy), rooms: map[netplay.PeerID]*gameserver.Room{}})
	}
	defer func() {
		for _, t := range transports {
			_ = t.srv.Close()
		}
	}()

	rooms := gameserver.NewRooms()
	rooms.EmptyTimeout = cfg.Rooms.EmptyTimeout
	rooms.SetCapacity(gameserver.Capacity{MaxRooms: cfg.Rooms.MaxRooms, MaxMembers: cfg.Rooms.MaxMembers}, nil)

	var health *http.Server
	if addr := cfg.Health.Addr; addr != "" {
		h := gameserver.NewHealth(nil, func() gameserver.Metrics {
			return gameserver.Metrics{Peers: peerCount(transports), Rooms: len(rooms.List())}
		})
		health = &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 5 * time.Second}
		go func() {
			if err := health.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				logger.Printf("health endpoint on %s: %v", addr, err)
			}
		}()
		defer func() { _ = health.Close() }()
	}

	var ticks, relayed atomic.Uint64
	match := &gameserver.Match{
		Name: "example",
		Rate: cfg.Match.Rate,
		Update: func(time.Duration) {
			for _, t := range transports {
				t.step(rooms, cfg.Rooms.DefaultCapacity, logger, &relayed)
			}
			rooms.Tick()
			ticks.Add(1)
		},
	}
	err := (&gameserver.Runner{Matches: []*gameserver.Match{match}}).Run(ctx)
	logger.Printf("stopped after %d ticks and %d relayed packets", ticks.Load(), relayed.Load())
	return err
}

// step admits peers to rooms, enforces the per-peer limits and relays accepted packets within a room.
func (t *listener) step(rooms *gameserver.Rooms, capacity int, logger *log.Logger, relayed *atomic.Uint64) {
	for ev, ok := t.srv.NextEvent(); ok; ev, ok = t.srv.NextEvent() {
		switch ev.Kind {
		case netplay.PeerJoined:
			room, err := joinRoom(rooms, capacity, ev.Peer)
			if err != nil {
				logger.Printf("%s peer %d: %v", t.name, ev.Peer, err)
				continue
			}
			t.rooms[ev.Peer] = room
			logger.Printf("%s peer %d joined room %d", t.name, ev.Peer, room.ID())
		case netplay.PeerLeft:
			if room := t.rooms[ev.Peer]; room != nil {
				rooms.Leave(room.ID(), ev.Peer)
				delete(t.rooms, ev.Peer)
			}
			t.guard.Reset(ev.Peer)
		}
	}
	for packet, ok := t.srv.Recv(); ok; packet, ok = t.srv.Recv() {
		action, err := t.guard.Check(packet.From, packet)
		if action == gameserver.GuardDisconnect {
			_ = t.srv.Kick(packet.From, err.Error())
			continue
		}
		if action != gameserver.GuardAllow {
			continue
		}
		room := t.rooms[packet.From]
		if room == nil {
			continue
		}
		if err := room.Deliver(packet.From, packet); err != nil {
			logger.Printf("%s peer %d: %v", t.name, packet.From, err)
			continue
		}
		relayed.Add(1)
		drainRoom(room)
	}
}

// joinRoom seats peer in the lowest-numbered public room with a free seat, or opens one with capacity seats.
func joinRoom(rooms *gameserver.Rooms, capacity int, peer netplay.PeerID) (*gameserver.Room, error) {
	var pick uint64
	for _, info := range rooms.List() {
		if info.Private || info.State == gameserver.RoomRunning || info.Members >= info.Capacity {
			continue
		}
		if pick == 0 || info.ID < pick {
			pick = info.ID
		}
	}
	if pick == 0 {
		room, err := rooms.Create(capacity, false)
		if err != nil {
			return nil, err
		}
		if _, err := rooms.Join(room.ID(), peer); err != nil {
			return nil, err
		}
		return room, nil
	}
	join, err := rooms.Join(pick, peer)
	if err != nil {
		return nil, err
	}
	return join.Room, nil
}

// drainRoom reads the room's inboxes so a relayed packet is not kept past the frame that delivered it; a game's simulation reads them instead.
func drainRoom(room *gameserver.Room) {
	for _, member := range room.Members() {
		for {
			if _, ok := room.Recv(member); !ok {
				break
			}
		}
	}
}

// guardFor builds the per-peer guard the limits section describes.
func guardFor(cfg *gameserver.Config, policy gameserver.LimitPolicy) *gameserver.Guard {
	l := cfg.Limits
	return &gameserver.Guard{
		Policy: policy,
		Limits: gameserver.Limits{
			PacketsPerSecond:   l.PacketsPerSecond,
			BytesPerSecond:     l.BytesPerSecond,
			BurstPackets:       l.BurstPackets,
			BurstBytes:         l.BurstBytes,
			MaxMessageSize:     l.MaxMessageSize,
			MaxPendingReliable: l.MaxPendingReliable,
		},
	}
}

func peerCount(transports []*listener) int {
	n := 0
	for _, t := range transports {
		n += len(t.srv.Peers())
	}
	return n
}
