package main

import (
	"crypto/rand"
	"flag"
	"fmt"
	"io"
	"net/url"
	"strings"
)

// defaultServer is the relay a client connects to when its launch names none: one on this machine, as go tool nsgo dev -- -serve :8443 runs it.
const defaultServer = "ws://127.0.0.1:8443/versus"

// Launch is what the game was started with: a relay to run, or the relay and room a client connects to.
type Launch struct {
	// Serve is the address the relay listens on, such as ":8443"; empty for a client.
	Serve string
	// Server is the WebSocket URL of the relay the client connects to.
	Server string
	// Room is the code of the room the client joins on start, from an invite link or -room; empty to show the lobby.
	Room string
}

// parseLaunch reads the command line's -serve, -server and -room. A command line it cannot read, such as the flags a test binary or a platform passes, gives the defaults.
func parseLaunch(args []string) Launch {
	l := Launch{Server: defaultServer}
	fs := flag.NewFlagSet("versus", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&l.Serve, "serve", "", "run the relay on this address instead of the game, such as :8443")
	fs.StringVar(&l.Server, "server", defaultServer, "the WebSocket URL of the relay to play through")
	fs.StringVar(&l.Room, "room", "", "the code of the room to join on start")
	if fs.Parse(args) != nil {
		return Launch{Server: defaultServer}
	}
	l.Room = NormalizeCode(l.Room)
	return l
}

// withLink applies an invite link the game was opened with, such as the page's address on the web: its room parameter names the room to join, and its server parameter, when present, the relay.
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

// codeAlphabet leaves out letters and digits that read alike, such as O and 0.
const codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// codeLen is how many characters a new room code has.
const codeLen = 5

// NewRoomCode returns a random room code. The relay creates the room when its first player joins with the code.
func NewRoomCode() string {
	b := make([]byte, codeLen)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = codeAlphabet[int(b[i])%len(codeAlphabet)]
	}
	return string(b)
}

// NormalizeCode upper-cases a typed code and drops what cannot be part of one.
func NormalizeCode(s string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		if strings.ContainsRune(codeAlphabet, r) && b.Len() < 12 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// InviteLink adds the room code to base, the page's address on the web.
func InviteLink(base, code string) (string, error) {
	u, err := url.Parse(base)
	if err != nil {
		return "", fmt.Errorf("versus: invite base %q: %w", base, err)
	}
	q := u.Query()
	q.Set("room", code)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// RoomFromInvite returns the room code of an invite link, and whether it has one.
func RoomFromInvite(link string) (string, bool) {
	u, err := url.Parse(link)
	if err != nil {
		return "", false
	}
	code := NormalizeCode(u.Query().Get("room"))
	return code, code != ""
}
