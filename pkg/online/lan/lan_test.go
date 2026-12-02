package lan

import (
	"bytes"
	"errors"
	"maps"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestGameValidateAndTXTRoundTrip(t *testing.T) {
	g := Game{
		Name:      "Ana's Game",
		Type:      "_MyGame._UDP",
		Version:   "1.4.2",
		Port:      7777,
		Transport: TransportUDP,
		Players:   2,
		Capacity:  4,
		Password:  true,
		State:     "waiting",
		Info: map[string]string{
			"mode": "coop",
			"map":  "caverns",
		},
	}
	if err := g.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}

	wire, err := g.EncodeTXT()
	if err != nil {
		t.Fatalf("EncodeTXT: %v", err)
	}
	// Deterministic encoding: repeated calls produce identical bytes.
	wire2, err := g.EncodeTXT()
	if err != nil || !bytes.Equal(wire, wire2) {
		t.Fatalf("EncodeTXT not deterministic: err=%v", err)
	}

	decodedMap, err := DecodeTXT(wire)
	if err != nil {
		t.Fatalf("DecodeTXT: %v", err)
	}
	if !maps.Equal(decodedMap, g.TXT()) {
		t.Fatalf("DecodeTXT map = %v, want %v", decodedMap, g.TXT())
	}

	svc, err := g.LocalService()
	if err != nil {
		t.Fatalf("LocalService: %v", err)
	}
	svc.Host = "ana.local."
	got := FromService(svc)
	want := g.Clone()
	want.Type = "_mygame._udp"
	want.Address = "ana.local."
	if !got.Equal(want) {
		t.Fatalf("FromService = %+v, want %+v", got, want)
	}
	if got.Addr() != "ana.local.:7777" {
		t.Fatalf("Addr() = %q, want ana.local.:7777", got.Addr())
	}
}

func TestGameValidationErrors(t *testing.T) {
	validBase := Game{
		Name:     "Host",
		Type:     "_game._udp",
		Port:     7777,
		Players:  1,
		Capacity: 4,
	}

	cases := []struct {
		name string
		mod  func(*Game)
	}{
		{"empty name", func(g *Game) { g.Name = "" }},
		{"name too long", func(g *Game) { g.Name = strings.Repeat("a", MaxNameBytes+1) }},
		{"name nul", func(g *Game) { g.Name = "a\x00b" }},
		{"name invalid utf8", func(g *Game) { g.Name = string([]byte{0xff, 0xfe}) }},
		{"empty type", func(g *Game) { g.Type = "" }},
		{"bad type missing underscore", func(g *Game) { g.Type = "game._udp" }},
		{"bad type protocol", func(g *Game) { g.Type = "_game._sctp" }},
		{"bad type double hyphen", func(g *Game) { g.Type = "_my--game._udp" }},
		{"port zero", func(g *Game) { g.Port = 0 }},
		{"port too large", func(g *Game) { g.Port = 65536 }},
		{"unsupported transport", func(g *Game) { g.Transport = Transport("quic-custom") }},
		{"negative players", func(g *Game) { g.Players = -1 }},
		{"negative capacity", func(g *Game) { g.Capacity = -1 }},
		{"players exceed capacity", func(g *Game) { g.Players = 5; g.Capacity = 4 }},
		{"invalid version utf8", func(g *Game) { g.Version = string([]byte{0x80}) }},
		{"state nul", func(g *Game) { g.State = "waiting\x00" }},
		{"reserved info key", func(g *Game) { g.Info = map[string]string{"Players": "2/4"} }},
		{"reserved transport info key", func(g *Game) { g.Info = map[string]string{"transport": "ws"} }},
		{"invalid info key eq", func(g *Game) { g.Info = map[string]string{"a=b": "1"} }},
		{"invalid info key ctrl", func(g *Game) { g.Info = map[string]string{"bad\nkey": "1"} }},
		{"duplicate case-insensitive info key", func(g *Game) { g.Info = map[string]string{"Map": "a", "map": "b"} }},
		{"info value invalid utf8", func(g *Game) { g.Info = map[string]string{"map": string([]byte{0xff})} }},
		{"info entry exceeds 255 bytes", func(g *Game) { g.Info = map[string]string{"k": strings.Repeat("x", MaxTXTEntryBytes)} }},
		{"too many info keys", func(g *Game) {
			g.Info = make(map[string]string, MaxInfoKeys+1)
			for i := range MaxInfoKeys + 1 {
				g.Info["k"+string(rune('a'+i/26))+string(rune('a'+i%26))] = "1"
			}
		}},
		{"total TXT exceeds MaxTXTBytes", func(g *Game) {
			g.Info = make(map[string]string, 10)
			val := strings.Repeat("v", 180)
			for i := range 10 {
				g.Info["k"+string(rune('a'+i))] = val
			}
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := validBase.Clone()
			tc.mod(&g)
			if err := g.Validate(); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestTransportInferenceAndWebSocketURL(t *testing.T) {
	udpGame := Game{Name: "U", Type: "_mygame._udp", Address: "fe80::1", Port: 7777}
	if udpGame.EffectiveTransport() != TransportUDP {
		t.Fatalf("EffectiveTransport = %q, want udp", udpGame.EffectiveTransport())
	}
	if udpGame.Addr() != "[fe80::1]:7777" {
		t.Fatalf("IPv6 Addr = %q", udpGame.Addr())
	}
	if udpGame.WebSocketURL("/ws") != "" {
		t.Fatalf("UDP WebSocketURL = %q, want empty", udpGame.WebSocketURL("/ws"))
	}

	wsGame := Game{Name: "W", Type: "_mygame._tcp", Address: "192.168.1.9", Port: 8080}
	if wsGame.EffectiveTransport() != TransportWebSocket {
		t.Fatalf("EffectiveTransport = %q, want ws", wsGame.EffectiveTransport())
	}
	if wsGame.WebSocketURL("game") != "ws://192.168.1.9:8080/game" {
		t.Fatalf("WebSocketURL = %q", wsGame.WebSocketURL("game"))
	}

	wssGame := Game{Name: "S", Type: "_mygame._udp", Address: "lan.local.", Port: 8443, Transport: TransportWebSocketTLS}
	if wssGame.WebSocketURL("/ws") != "wss://lan.local.:8443/ws" {
		t.Fatalf("WSS WebSocketURL = %q", wssGame.WebSocketURL("/ws"))
	}

	// Already-bracketed IPv6 must not double-bracket.
	bracketed := Game{Name: "B", Type: "_mygame._tcp", Address: "[fe80::1]", Port: 8080}
	if bracketed.Addr() != "[fe80::1]:8080" {
		t.Fatalf("bracketed IPv6 Addr = %q", bracketed.Addr())
	}
	if bracketed.WebSocketURL("/play") != "ws://[fe80::1]:8080/play" {
		t.Fatalf("bracketed IPv6 WebSocketURL = %q", bracketed.WebSocketURL("/play"))
	}

	// IPv6 link-local zone IDs (including hex-prefixed names like af0) must RFC 6874 escape % as %25.
	for _, zone := range []string{"en0", "af0"} {
		zoned := Game{Name: "Z", Type: "_mygame._tcp", Address: "fe80::1%" + zone, Port: 8080}
		wantAddr := "[fe80::1%" + zone + "]:8080"
		if zoned.Addr() != wantAddr {
			t.Fatalf("zoned IPv6 Addr(%s) = %q, want %q", zone, zoned.Addr(), wantAddr)
		}
		gotURL := zoned.WebSocketURL("/play")
		wantURL := "ws://[fe80::1%25" + zone + "]:8080/play"
		if gotURL != wantURL {
			t.Fatalf("zoned IPv6 WebSocketURL(%s) = %q, want %q", zone, gotURL, wantURL)
		}
		parsed, err := url.Parse(gotURL)
		if err != nil || parsed.Host != wantAddr || parsed.Path != "/play" {
			t.Fatalf("url.Parse(%q) = (%+v, %v), want Host=%q Path=/play", gotURL, parsed, err, wantAddr)
		}
	}

	// Untrusted / injected hosts and control-char paths must be refused.
	for _, badHost := range []string{
		"evil.com/pwn#",
		"user@evil.com",
		"evil.com?x=1",
		"evil.com\r\nX-Test: 1",
		"host:9999",
		"fe80::1%en0/evil#",
		"a..b.local",
		".",
	} {
		g := Game{Name: "Bad", Type: "_mygame._tcp", Address: badHost, Port: 8080}
		if g.Addr() != "" || g.WebSocketURL("/ws") != "" {
			t.Fatalf("host %q not rejected: Addr=%q URL=%q", badHost, g.Addr(), g.WebSocketURL("/ws"))
		}
		fs := FromService(core.LocalService{Name: "Bad", Type: "_mygame._tcp", Host: badHost, Port: 8080})
		if fs.Address != "" || fs.Addr() != "" {
			t.Fatalf("FromService(%q) kept unsafe host: %+v", badHost, fs)
		}
	}
	if wsGame.WebSocketURL("/ws\r\nInject: 1") != "" {
		t.Fatal("WebSocketURL accepted CRLF in path")
	}
}

func TestUntrustedMalformedTXTAndDecodeBounds(t *testing.T) {
	// Malformed remote TXT fields must never panic or produce negative/overflow counts.
	bad := map[string]string{
		"name":      strings.Repeat("n", MaxNameBytes+20),
		"players":   "999999999999999999999999/4",
		"password":  "yes",
		"transport": "pigeon",
		"version":   "1.0\x00bad",
		"state":     string([]byte{0xff}),
		"bad=key":   "ignored",
		"oversized": strings.Repeat("x", MaxTXTEntryBytes+10),
		"good":      "ok",
	}
	// Also flood 200 extra keys to verify MaxInfoKeys cap.
	for i := range 200 {
		bad["extra_"+string(rune('a'+i/26))+string(rune('a'+i%26))] = "v"
	}

	g := FromService(core.LocalService{
		Name: "FallbackHost",
		Type: "_mygame._udp",
		Host: "10.0.0.5",
		Port: 99999, // invalid port -> clamped to 0
		TXT:  bad,
	})
	if g.Name != "FallbackHost" {
		t.Fatalf("Name = %q, want FallbackHost", g.Name)
	}
	if g.Players != 0 || g.Capacity != 0 {
		t.Fatalf("Players/Capacity = %d/%d, want 0/0", g.Players, g.Capacity)
	}
	if g.Password {
		t.Fatalf("Password = true, want false")
	}
	if g.Transport != TransportUDP {
		t.Fatalf("Transport = %q, want udp fallback", g.Transport)
	}
	if g.Port != 0 || g.Addr() != "" {
		t.Fatalf("Port=%d Addr=%q, want 0/empty", g.Port, g.Addr())
	}
	if len(g.Info) > MaxInfoKeys {
		t.Fatalf("len(Info) = %d > MaxInfoKeys (%d)", len(g.Info), MaxInfoKeys)
	}

	// Players > Capacity must be rejected cleanly to 0/0.
	g2 := ParseTXT(map[string]string{"players": "6/4"})
	if g2.Players != 0 || g2.Capacity != 0 {
		t.Fatalf("players 6/4 parsed as %d/%d, want 0/0", g2.Players, g2.Capacity)
	}

	// DecodeTXT rejects truncated and oversized payloads cleanly.
	if _, err := DecodeTXT([]byte{10, 'a', '=', 'b'}); err == nil {
		t.Fatal("DecodeTXT accepted truncated entry")
	}
	if _, err := DecodeTXT(make([]byte, MaxTXTBytes+1)); err == nil {
		t.Fatal("DecodeTXT accepted oversized record")
	}

	// Flood of custom keys in wire TXT must not starve reserved keys appearing later.
	var wire []byte
	for i := range MaxInfoKeys + 10 {
		entry := "k" + string(rune('a'+i/26)) + string(rune('a'+i%26)) + "=1"
		wire = append(wire, byte(len(entry)))
		wire = append(wire, entry...)
	}
	for _, entry := range []string{"name=Survivor", "players=2/4", "transport=ws"} {
		wire = append(wire, byte(len(entry)))
		wire = append(wire, entry...)
	}
	decoded, err := DecodeTXT(wire)
	if err != nil {
		t.Fatalf("DecodeTXT flood: %v", err)
	}
	if decoded["name"] != "Survivor" || decoded["players"] != "2/4" || decoded["transport"] != "ws" {
		t.Fatalf("reserved keys starved by custom key flood: %v", decoded)
	}
	if len(decoded) != MaxInfoKeys+3 {
		t.Fatalf("len(decoded) = %d, want %d", len(decoded), MaxInfoKeys+3)
	}
}

type fakeDiscoveryHost struct {
	mu           sync.Mutex
	advertised   []core.LocalService
	stops        int
	advErrCb     []func(error)
	browseCb     func(core.ServiceEvent)
	browseStops  int
	advertiseErr error
	browseErr    error
}

func (f *fakeDiscoveryHost) AdvertiseService(svc core.LocalService, onError func(error)) (func(), error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.advertiseErr != nil {
		return nil, f.advertiseErr
	}
	svc.TXT = maps.Clone(svc.TXT)
	f.advertised = append(f.advertised, svc)
	f.advErrCb = append(f.advErrCb, onError)
	stopped := false
	return func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		if !stopped {
			stopped = true
			f.stops++
		}
	}, nil
}

func (f *fakeDiscoveryHost) BrowseServices(_ string, found func(core.ServiceEvent)) (func(), error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.browseErr != nil {
		return nil, f.browseErr
	}
	f.browseCb = found
	stopped := false
	return func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		if !stopped {
			stopped = true
			f.browseStops++
		}
	}, nil
}

func TestAdvertiseUpdateRefreshStopAndStaleErrors(t *testing.T) {
	fh := &fakeDiscoveryHost{}
	var gotErrs []error
	var errMu sync.Mutex

	initial := Game{
		Name:     "Cave Party",
		Type:     "_caverun._udp",
		Version:  "1.0.0",
		Port:     7777,
		Players:  1,
		Capacity: 4,
		State:    "waiting",
	}
	adv, err := advertiseOn(fh, initial, func(e error) {
		errMu.Lock()
		gotErrs = append(gotErrs, e)
		errMu.Unlock()
	})
	if err != nil {
		t.Fatalf("advertiseOn: %v", err)
	}
	if len(fh.advertised) != 1 || fh.advertised[0].TXT["players"] != "1/4" {
		t.Fatalf("initial advertised = %+v", fh.advertised)
	}

	// No-op Update with identical game must not churn mDNS registration.
	if err := adv.Update(initial); err != nil {
		t.Fatalf("no-op Update: %v", err)
	}
	if len(fh.advertised) != 1 || fh.stops != 0 {
		t.Fatalf("no-op Update republished: adv=%d stops=%d", len(fh.advertised), fh.stops)
	}

	// Invalid Update leaves existing advertisement untouched.
	bad := initial
	bad.Players = 9
	if err := adv.Update(bad); err == nil {
		t.Fatal("expected validation error for players > capacity")
	}
	if len(fh.advertised) != 1 || fh.stops != 0 {
		t.Fatalf("invalid Update disturbed active advertisement: adv=%d stops=%d", len(fh.advertised), fh.stops)
	}

	// SetPlayers refreshes TXT cleanly.
	if err := adv.SetPlayers(2); err != nil {
		t.Fatalf("SetPlayers: %v", err)
	}
	if len(fh.advertised) != 2 || fh.stops != 1 || fh.advertised[1].TXT["players"] != "2/4" {
		t.Fatalf("after SetPlayers: adv=%+v stops=%d", fh.advertised, fh.stops)
	}

	// Stale error from registration #1 must be suppressed after Update.
	fh.advErrCb[0](errors.New("stale error"))
	// Active error from registration #2 reaches callback.
	activeErr := errors.New("avahi disconnected")
	fh.advErrCb[1](activeErr)

	// SetLobby updates state, password, and extra settings.
	if err := adv.SetLobby("running", 4, 4, true, map[string]string{"mode": "hard"}); err != nil {
		t.Fatalf("SetLobby: %v", err)
	}
	last := fh.advertised[len(fh.advertised)-1]
	if last.TXT["state"] != "running" || last.TXT["players"] != "4/4" || last.TXT["password"] != "true" || last.TXT["mode"] != "hard" {
		t.Fatalf("after SetLobby TXT = %v", last.TXT)
	}

	// Stop is idempotent and suppresses subsequent async errors and Updates.
	adv.Stop()
	adv.Stop()
	fh.advErrCb[2](errors.New("after stop"))
	if err := adv.SetPlayers(3); !errors.Is(err, ErrAdvertisementStopped) {
		t.Fatalf("SetPlayers after Stop = %v, want ErrAdvertisementStopped", err)
	}

	errMu.Lock()
	defer errMu.Unlock()
	if len(gotErrs) != 1 || gotErrs[0] != activeErr {
		t.Fatalf("gotErrs = %v, want [%v]", gotErrs, activeErr)
	}
}

func TestBrowseEventsRemovalErrorAndStop(t *testing.T) {
	fh := &fakeDiscoveryHost{}
	var events []Event
	stop, err := browseOn(fh, "_MyGame._TCP", func(ev Event) {
		events = append(events, ev)
	})
	if err != nil {
		t.Fatalf("browseOn: %v", err)
	}

	fh.browseCb(core.ServiceEvent{
		Service: core.LocalService{
			Name: "Bob",
			Type: "_mygame._tcp",
			Host: "bob.local.",
			Port: 8080,
			TXT: map[string]string{
				"name":      "Bob's WS Lobby",
				"version":   "2.0",
				"players":   "2/6",
				"password":  "true",
				"transport": "ws",
				"state":     "waiting",
				"map":       "arena",
			},
		},
	})
	fh.browseCb(core.ServiceEvent{
		Service: core.LocalService{Name: "Bob", Type: "_mygame._tcp"},
		Removed: true,
	})
	browseErr := errors.New("local network denied")
	fh.browseCb(core.ServiceEvent{Err: browseErr})

	stop()
	stop()
	// Events after stop are ignored.
	fh.browseCb(core.ServiceEvent{Service: core.LocalService{Name: "Late"}})

	if fh.browseStops != 1 {
		t.Fatalf("browseStops = %d, want 1", fh.browseStops)
	}
	if len(events) != 3 {
		t.Fatalf("len(events) = %d, want 3: %+v", len(events), events)
	}
	g := events[0].Game
	if g.Name != "Bob's WS Lobby" || g.Transport != TransportWebSocket || g.Players != 2 || g.Capacity != 6 || !g.Password || g.State != "waiting" || g.Info["map"] != "arena" || g.WebSocketURL("/") != "ws://bob.local.:8080/" {
		t.Fatalf("discovered game = %+v", g)
	}
	if !events[1].Removed || events[1].Game.Name != "Bob" {
		t.Fatalf("removal event = %+v", events[1])
	}
	if !errors.Is(events[2].Err, browseErr) {
		t.Fatalf("error event = %+v", events[2])
	}
}

func TestAdvertiseConcurrentAccessRace(t *testing.T) {
	fh := &fakeDiscoveryHost{}
	adv, err := advertiseOn(fh, Game{Name: "Race", Type: "_race._udp", Port: 7000, Players: 1, Capacity: 8}, nil)
	if err != nil {
		t.Fatalf("advertiseOn: %v", err)
	}
	var wg sync.WaitGroup
	for i := range 4 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := range 20 {
				_ = adv.SetPlayers((id+j)%8 + 1)
				_ = adv.Game()
			}
		}(i)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		adv.Stop()
	}()
	wg.Wait()
}
