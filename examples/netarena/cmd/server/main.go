//go:build !js

// Command server runs the netarena dedicated server over WebSocket and/or UDP.
// Each transport is driven by a gameserver.Host that admits peers into rooms and
// starts one fixed-step arena match per active room at run time.
//
//	go run ./cmd/server -ws :8443 -udp :8444
package main

import (
	"context"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/nsgo-dev/game/examples/netarena/arena"
	"github.com/nsgo-dev/game/pkg/online/netplay"
)

func main() {
	wsAddr := flag.String("ws", ":8443", "WebSocket listen address (empty disables WebSocket)")
	udpAddr := flag.String("udp", ":8444", "UDP listen address (empty disables UDP)")
	roomSize := flag.Int("room-size", 4, "maximum players per room")
	rate := flag.Int("rate", arena.DefaultTickRate, "fixed match tick rate in Hz")
	idle := flag.Duration("idle", 2*time.Minute, "stop an empty room's match after this duration")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger := log.New(os.Stderr, "netarena-server: ", 0)
	if err := run(ctx, *wsAddr, *udpAddr, arena.ServerConfig{
		RoomCapacity: *roomSize,
		TickRate:     *rate,
		IdleTimeout:  *idle,
	}, logger); err != nil {
		logger.Fatalf("exit: %v", err)
	}
}

func run(ctx context.Context, wsAddr, udpAddr string, cfg arena.ServerConfig, logger *log.Logger) error {
	if wsAddr == "" && udpAddr == "" {
		return errors.New("at least one of -ws or -udp must be set")
	}

	var servers []*arena.Server
	var closers []func() error

	if wsAddr != "" {
		ws, err := netplay.ListenWebSocket(wsAddr, 1, netplay.Auth{})
		if err != nil {
			return fmt.Errorf("listen websocket %s: %w", wsAddr, err)
		}
		logger.Printf("listening on ws://%s", ws.Addr())
		servers = append(servers, arena.NewServer(ws, cfg))
		closers = append(closers, ws.Close)
	}
	if udpAddr != "" {
		udp, err := netplay.ListenUDPServer(udpAddr, 1, netplay.Auth{})
		if err != nil {
			for _, closeFn := range closers {
				_ = closeFn()
			}
			return fmt.Errorf("listen udp %s: %w", udpAddr, err)
		}
		logger.Printf("listening on udp://%s (pubkey=%s)", udp.Addr(), hex.EncodeToString(udp.PublicKey().Bytes()))
		servers = append(servers, arena.NewServer(udp, cfg))
		closers = append(closers, udp.Close)
	}
	defer func() {
		for _, closeFn := range closers {
			_ = closeFn()
		}
	}()

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	errCh := make(chan error, len(servers))
	var wg sync.WaitGroup
	for _, srv := range servers {
		wg.Add(1)
		go func(s *arena.Server) {
			defer wg.Done()
			if err := s.Run(runCtx); err != nil {
				errCh <- err
				cancel()
			}
		}(srv)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			return err
		}
	}
	return nil
}
