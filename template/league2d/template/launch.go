package main

import (
	"flag"
	"io"
	"net/url"
)

// defaultServer is the server a client plays against when its launch names none: the account and leaderboard server on this machine, as go tool nsgo dev -- -serve :8443 runs it.
const defaultServer = "http://127.0.0.1:8443"

// defaultDataDir is where the server keeps its signing key, accounts and scores when -data names no directory; .gitignore already leaves .game/ out of the repository.
const defaultDataDir = ".game/server"

// Launch is what the game was started with: a server to run, or the server a client plays against.
type Launch struct {
	// Serve is the address the server listens on, such as ":8443"; empty for a client.
	Serve string
	// Data is the directory the server keeps its key, accounts and scores in.
	Data string
	// Server is the base URL of the server the client plays against, which serves the account service under /accounts/ and the leaderboard service under /leaderboard/.
	Server string
}

// parseLaunch reads the command line's -serve, -data and -server. A command line it cannot read, such as the flags a test binary or a platform passes, gives the defaults.
func parseLaunch(args []string) Launch {
	l := Launch{Data: defaultDataDir, Server: defaultServer}
	fs := flag.NewFlagSet("league", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&l.Serve, "serve", "", "run the account and leaderboard server on this address instead of the game, such as :8443")
	fs.StringVar(&l.Data, "data", defaultDataDir, "the directory the server keeps its signing key, accounts and scores in")
	fs.StringVar(&l.Server, "server", defaultServer, "the base URL of the server to play against")
	if fs.Parse(args) != nil {
		return Launch{Data: defaultDataDir, Server: defaultServer}
	}
	return l
}

// withLink applies the link the game was opened with, such as the page's address on the web: its server parameter, when present, names the server.
func (l Launch) withLink(link string) Launch {
	if u, err := url.Parse(link); err == nil {
		if s := u.Query().Get("server"); s != "" {
			l.Server = s
		}
	}
	return l
}
