//go:build !js

package main

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/online/gameserver"
	"github.com/nsgo-dev/game/pkg/online/netplay"
)

func TestInitWritesAParsableConfigAndRefusesToReplaceIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "server.yaml")
	if err := runInit([]string{"-config", path}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := gameserver.ParseConfig(data)
	if err != nil {
		t.Fatalf("init wrote a config serve cannot read: %v\n%s", err, data)
	}
	if cfg.Match.Rate != 60 || cfg.Listen.WebSocket.Addr == "" {
		t.Fatalf("init wrote %+v", cfg)
	}
	if err := runInit([]string{"-config", path}); err == nil {
		t.Fatal("init replaced an existing config without -force")
	}
	if err := runInit([]string{"-config", path, "-force"}); err != nil {
		t.Fatalf("init -force: %v", err)
	}
}

func TestServeStartsOnEveryConfiguredEndpointAndStops(t *testing.T) {
	path := filepath.Join(t.TempDir(), "server.yaml")
	if err := runInit([]string{"-config", path}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := gameserver.ParseConfig(data)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Listen.WebSocket.Addr = "127.0.0.1:0"
	cfg.Listen.UDP.Addr = "127.0.0.1:0"
	cfg.Health.Addr = "127.0.0.1:0"
	cfg.Match.Rate = 60

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serve(ctx, cfg, log.New(io.Discard, "", 0)) }()
	time.Sleep(200 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve did not stop after its context was cancelled")
	}
}

func TestServeDrainsOnSignalAndShortCircuitsOnSecondSignal(t *testing.T) {
	cfg := gameserver.DefaultConfig()
	cfg.Listen.WebSocket.Addr = "127.0.0.1:0"
	cfg.Listen.UDP.Addr = ""
	cfg.Health.Addr = "127.0.0.1:0"
	cfg.Match.Rate = 60

	type addrs struct {
		ws, health string
	}
	readyCh := make(chan addrs, 1)
	refusedCh := make(chan struct{}, 1)

	serveCtx, firstSignal := context.WithCancel(context.Background())
	defer firstSignal()
	drainCtx, secondSignal := context.WithCancel(context.Background())
	defer secondSignal()

	done := make(chan error, 1)
	go func() {
		done <- serveWithOptions(serveCtx, drainCtx, &cfg, serveOptions{
			logger:        log.New(io.Discard, "", 0),
			drainDeadline: 30 * time.Second,
			onListen: func(wsAddr, _, healthAddr string) {
				readyCh <- addrs{ws: wsAddr, health: healthAddr}
			},
			onDrainStep: func(step gameserver.DrainStep, _ time.Duration, _ error) {
				if step == gameserver.DrainStepRefuseSessions {
					refusedCh <- struct{}{}
				}
			},
		})
	}()

	bound := <-readyCh

	// Before shutdown, /readyz is 200 and a player joins a room.
	resp, err := http.Get("http://" + bound.health + "/readyz")
	if err != nil {
		t.Fatalf("GET /readyz: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("initial /readyz = %d, want 200", resp.StatusCode)
	}

	wsURL := "ws://" + bound.ws
	cli, err := netplay.DialWebSocket(wsURL, nil)
	if err != nil {
		t.Fatalf("dial first client: %v", err)
	}
	defer func() { _ = cli.Close() }()

	// Wait until the server loop has admitted the client into a room.
	deadline := time.Now().Add(2 * time.Second)
	for {
		resp, err := http.Get("http://" + bound.health + "/metrics")
		if err != nil {
			t.Fatalf("GET /metrics: %v", err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if strings.Contains(string(body), "nsgo_server_rooms 1") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("client never seated in room; metrics:\n%s", body)
		}
		time.Sleep(10 * time.Millisecond)
	}

	// First signal starts the drain: /readyz turns 503, new handshakes are refused with draining, and the active room keeps the server waiting.
	firstSignal()
	select {
	case <-refusedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("drain did not reach refuse sessions step")
	}

	resp, err = http.Get("http://" + bound.health + "/readyz")
	if err != nil {
		t.Fatalf("GET /readyz while draining: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("draining /readyz = %d, want 503", resp.StatusCode)
	}

	if _, err := netplay.DialWebSocket(wsURL, nil); err == nil {
		t.Fatal("new client dialed successfully during drain")
	} else {
		var rej *netplay.RejectError
		if !errors.As(err, &rej) || rej.Code != netplay.RejectMaintenance || rej.Reason != "draining" {
			t.Fatalf("new client err = %v, want RejectMaintenance(draining)", err)
		}
	}

	// Second signal short-circuits the 30s room wait and kicks the remaining peer with "shutdown".
	secondSignal()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serveWithOptions: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("second signal did not short-circuit drain")
	}

	waitDeadline := time.Now().Add(2 * time.Second)
	for cli.State() != netplay.ConnDisconnected && time.Now().Before(waitDeadline) {
		time.Sleep(5 * time.Millisecond)
	}
	var kick *netplay.KickError
	if err := cli.Err(); !errors.As(err, &kick) || kick.Reason != "shutdown" || !errors.Is(err, netplay.ErrKicked) {
		t.Fatalf("existing client Err = %v (state=%s), want KickError(shutdown)", err, cli.State())
	}
}
