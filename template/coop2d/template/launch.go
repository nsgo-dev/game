package main

import (
	"flag"
	"io"
	"net/url"
)

// defaultServer is the server a client connects to when its launch names none: a dedicated server on this machine, as go tool nsgo dev -- -serve :8443 runs it.
const defaultServer = "ws://127.0.0.1:8443/coop"

// Launch is what the game was started with: a dedicated server to run, or the server and room a client connects to.
type Launch struct {
	// Serve is the address the dedicated server listens on, such as ":8443"; empty for a client.
	Serve string
	// Server is the WebSocket URL of the server the client connects to.
	Server string
	// Room is the code of the room the client joins on start, from an invite link or -room; empty to show the lobby.
	Room string
}

// parseLaunch reads the command line's -serve, -server and -room. A command line it cannot read, such as the flags a test binary or a platform passes, gives the defaults.
func parseLaunch(args []string) Launch {
	l := Launch{Server: defaultServer}
	fs := flag.NewFlagSet("coop", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&l.Serve, "serve", "", "run the dedicated server on this address instead of the game, such as :8443")
	fs.StringVar(&l.Server, "server", defaultServer, "the WebSocket URL of the server to play on")
	fs.StringVar(&l.Room, "room", "", "the code of the room to join on start")
	if fs.Parse(args) != nil {
		return Launch{Server: defaultServer}
	}
	return l
}

// withLink applies an invite link the game was opened with, such as the page's address on the web: its room parameter names the room to join, and its server parameter, when present, the server.
func (l Launch) withLink(link string) Launch {
	if code, ok := RoomFromInvite(link); ok {
		l.Room = code
	}
	if u, err := url.Parse(link); err == nil {
		if s := u.Query().Get("server"); s != "" {
			l.Server = s
		}
	}
	return l
}
