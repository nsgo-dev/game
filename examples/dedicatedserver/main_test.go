//go:build !js

package main

import (
	"context"
	"io"
	"log"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/online/gameserver"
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
