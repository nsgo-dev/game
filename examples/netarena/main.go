// Command netarena is a multiplayer orb-chase arena game with a playable NSGo
// client and a dedicated server (cmd/server) wired through gameserver.Host.
//
// Run the dedicated server:
//
//	go run ./cmd/server -ws :8443 -udp :8444
//
// Run one or more clients connected to it:
//
//	go tool nsgo dev -- -ws ws://127.0.0.1:8443
//
// With -ws empty (the default), the client runs an embedded in-process
// gameserver.Host over netplay's loopback transport so it is playable right away.
package main

import (
	"flag"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
)

func main() {
	wsURL := flag.String("ws", "", "dedicated server WebSocket URL (empty runs a local loopback Host)")
	roomTag := flag.String("room", "", "optional room tag to join (empty uses quick join)")
	flag.Parse()

	opts := clientOptions{
		wsURL:   *wsURL,
		roomTag: *roomTag,
	}
	nsgo.Run(
		func(cx *core.Scope) core.Node {
			_, node := newClientApp(cx, opts)
			return node
		},
		nsgo.WindowSize(windowWidth, windowHeight),
		nsgo.Appearance(core.AppearanceDark),
	)
}
