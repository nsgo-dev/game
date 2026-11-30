// Package inspect provides a read-only admin inspection HTTP handler, gated by an Authorize callback, that serves match, room, peer and Go runtime views as JSON and optionally pprof, for servers that do not use package gameserver.
//
// Package inspect is experimental: its API and documented formats may change in a minor release. See the API stability policy.
package inspect

import (
	"encoding/json"
	"net/http"
	"net/http/pprof"
	"runtime"
	"time"
)

// Match is one match the server runs, as /admin/v1/matches lists it: its name, its tick rate in ticks per second, the ticks it has run and how many of them overran their budget.
type Match struct {
	Name     string `json:"name"`
	Rate     int    `json:"rate"`
	Ticks    uint64 `json:"ticks"`
	Overruns uint64 `json:"overruns"`
}

// Room is one room the server hosts, as /admin/v1/rooms lists it: its ID, its state, its member count and when it was created.
type Room struct {
	ID      uint64    `json:"id"`
	State   string    `json:"state"`
	Members int       `json:"members"`
	Created time.Time `json:"created"`
}

// Peer is one connected peer, as /admin/v1/peers lists it: its ID, the room it is in and how many messages wait in its inbox.
type Peer struct {
	ID    uint64 `json:"id"`
	Room  uint64 `json:"room"`
	Inbox int    `json:"inbox"`
}

// Runtime is the Go runtime view /admin/v1/runtime serves: the goroutine count, the bytes of allocated heap objects and the number of completed GC cycles. Its JSON keys match gameserver.RuntimeInfo.
type Runtime struct {
	Goroutines int    `json:"goroutines"`
	HeapBytes  uint64 `json:"heapBytes"`
	NumGC      uint32 `json:"numGC"`
}

// Provider supplies the match, room and peer lists the handler serves. The application implements it over its own server state.
type Provider interface {
	Matches() []Match
	Rooms() []Room
	Peers() []Peer
}

// Config configures NewHandler. Authorize decides whether a request may read the handler and is called for every route; when it is nil, every request is refused. Provider, when set, adds the /admin/v1/matches, /admin/v1/rooms and /admin/v1/peers routes. EnablePprof adds the /debug/pprof/ index, cmdline and profile routes behind the same check.
type Config struct {
	Authorize   func(*http.Request) bool
	Provider    Provider
	EnablePprof bool
}

// NewHandler returns a handler that serves c's routes as JSON: /admin/v1/runtime always, the Provider's lists when c.Provider is set and pprof when c.EnablePprof is true, each refused with 403 when c.Authorize is nil or returns false. Each request reads the Provider and the runtime afresh, so a route serves the values of the moment it is called.
func NewHandler(c Config) http.Handler {
	m := http.NewServeMux()
	auth := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if c.Authorize == nil || !c.Authorize(r) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
	write := func(snapshot func() any) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(snapshot())
		})
	}
	if p := c.Provider; p != nil {
		m.Handle("/admin/v1/matches", auth(write(func() any { return p.Matches() })))
		m.Handle("/admin/v1/rooms", auth(write(func() any { return p.Rooms() })))
		m.Handle("/admin/v1/peers", auth(write(func() any { return p.Peers() })))
	}
	m.Handle("/admin/v1/runtime", auth(write(func() any {
		var s runtime.MemStats
		runtime.ReadMemStats(&s)
		return Runtime{Goroutines: runtime.NumGoroutine(), HeapBytes: s.HeapAlloc, NumGC: s.NumGC}
	})))
	if c.EnablePprof {
		m.Handle("/debug/pprof/", auth(http.HandlerFunc(pprof.Index)))
		m.Handle("/debug/pprof/cmdline", auth(http.HandlerFunc(pprof.Cmdline)))
		m.Handle("/debug/pprof/profile", auth(http.HandlerFunc(pprof.Profile)))
	}
	return m
}
