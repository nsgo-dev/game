package main

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestClientAppPlaysOverEmbeddedLoopbackHost(t *testing.T) {
	var appState *clientApp
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		var node core.Node
		appState, node = newClientApp(cx, clientOptions{})
		return node
	}, nsgotest.Size(windowWidth, windowHeight))

	const step = time.Second / 60
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		app.Advance(step)
		if snap, ok := appState.client.Snapshot(); ok && snap.Tick >= 2 && len(snap.Players) == 1 {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}

	snap, ok := appState.client.Snapshot()
	if !ok || len(snap.Players) != 1 {
		t.Fatalf("client did not receive initial snapshot from local Host: ok=%v snap=%+v", ok, snap)
	}
	startX := snap.Players[0].X

	app.KeyDown("d")
	deadline = time.Now().Add(3 * time.Second)
	moved := false
	for time.Now().Before(deadline) {
		app.Advance(step)
		if cur, ok := appState.client.Snapshot(); ok && len(cur.Players) == 1 && cur.Players[0].X > startX+5 {
			moved = true
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	app.KeyUp("d")

	if !moved {
		cur, _ := appState.client.Snapshot()
		t.Fatalf("player did not move right after holding KeyD: startX=%v snap=%+v", startX, cur)
	}
}
