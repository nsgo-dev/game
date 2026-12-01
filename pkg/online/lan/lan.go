// Package lan is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package lan advertises and discovers multiplayer games on the local network
// over DNS-SD (wrapping NSGo's core.Scope.AdvertiseService and
// core.Scope.BrowseServices) with a validated game record and deterministic
// RFC 6763 TXT metadata.
package lan

import (
	"errors"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	// MaxNameBytes is the maximum UTF-8 byte length of a DNS-SD instance name (RFC 6763).
	MaxNameBytes = 63
	// MaxTXTEntryBytes is the maximum byte length of a single "key=value" TXT string (RFC 6763 §6.1).
	MaxTXTEntryBytes = 255
	// MaxTXTBytes is the maximum total wire size of a LAN game's DNS-SD TXT record so it fits in a single mDNS packet without fragmentation (RFC 6763 §6.2).
	MaxTXTBytes = 1300
	// MaxInfoKeys is the maximum number of custom Info TXT attributes carried by a Game advertisement or decoded from an untrusted remote record.
	MaxInfoKeys = 32
)

var (
	// ErrDiscoveryUnavailable reports that the current target does not provide local DNS-SD service discovery (for example, browser WebAssembly builds).
	ErrDiscoveryUnavailable = core.ErrDiscoveryUnavailable
	// ErrAdvertisementStopped reports an Update or SetPlayers call on an Advertisement that has already been stopped.
	ErrAdvertisementStopped = errors.New("lan: advertisement stopped")
)

// Transport identifies the netplay transport a LAN game accepts on its listening port.
type Transport string

const (
	// TransportUDP advertises a netplay UDPServer (the default for _udp service types).
	TransportUDP Transport = "udp"
	// TransportWebSocket advertises a plaintext netplay WebSocketServer (ws://).
	TransportWebSocket Transport = "ws"
	// TransportWebSocketTLS advertises a TLS netplay WebSocketServer (wss://).
	TransportWebSocketTLS Transport = "wss"
	// TransportWebTransport advertises an HTTP/3 QUIC netplay WebTransportServer (https://).
	TransportWebTransport Transport = "webtransport"
)

// Valid reports whether t is one of the recognized netplay transport identifiers.
func (t Transport) Valid() bool {
	switch t {
	case TransportUDP, TransportWebSocket, TransportWebSocketTLS, TransportWebTransport:
		return true
	default:
		return false
	}
}

// Reserved TXT keys owned by Game's structured fields.
const (
	txtKeyName      = "name"
	txtKeyVersion   = "version"
	txtKeyPlayers   = "players"
	txtKeyPassword  = "password"
	txtKeyTransport = "transport"
	txtKeyState     = "state"
)

func isReservedTXTKey(lowerKey string) bool {
	switch lowerKey {
	case txtKeyName, txtKeyVersion, txtKeyPlayers, txtKeyPassword, txtKeyTransport, txtKeyState:
		return true
	default:
		return false
	}
}

// Game describes a multiplayer game advertised or discovered on the local network.
type Game struct {
	// Name is the display name and DNS-SD instance label (1..63 valid UTF-8 bytes, no NUL).
	Name string
	// Type is the DNS-SD service type, such as "_mygame._udp" or "_mygame._tcp".
	Type string
	// Address is the resolved DNS hostname or IP address of a discovered game; ignored when advertising.
	Address string
	// Version is the game or protocol build string advertised in the TXT "version" attribute.
	Version string
	// Port is the listening port (1..65535).
	Port int
	// Transport names the netplay transport on Port ("udp", "ws", "wss", or "webtransport").
	// When empty, EffectiveTransport infers TransportUDP for "_udp" types and TransportWebSocket for "_tcp" types.
	Transport Transport
	// Players is the current player count in the game or lobby.
	Players int
	// Capacity is the maximum player count; zero means no fixed cap.
	Capacity int
	// Password reports whether joining requires a password.
	Password bool
	// State is the optional lobby or match state (such as "waiting", "running", or "ended"), matching gameserver.RoomState.String().
	State string
	// Info holds optional application or lobby TXT attributes (such as "mode" or "map").
	// Keys must be valid RFC 6763 printable ASCII without '=', unique case-insensitively,
	// and must not collide with reserved keys ("name", "version", "players", "password", "transport", "state").
	Info map[string]string
}

// EffectiveTransport returns g.Transport when set, or infers TransportUDP for
// "_udp" service types and TransportWebSocket for "_tcp" service types.
func (g Game) EffectiveTransport() Transport {
	if g.Transport != "" {
		return g.Transport
	}
	typ := strings.ToLower(strings.TrimSpace(g.Type))
	switch {
	case strings.HasSuffix(typ, "._udp"):
		return TransportUDP
	case strings.HasSuffix(typ, "._tcp"):
		return TransportWebSocket
	default:
		return ""
	}
}

// Addr returns the host:port address suitable for netplay.DialUDP or TCP dialing,
// bracketing IPv6 addresses automatically. It returns "" if Address is empty or
// invalid, or Port is out of range.
func (g Game) Addr() string {
	if g.Port < 1 || g.Port > 65535 {
		return ""
	}
	host := sanitizeHost(g.Address)
	if host == "" {
		return ""
	}
	return net.JoinHostPort(host, strconv.Itoa(g.Port))
}

// WebSocketURL formats a ws:// or wss:// URL for a WebSocket-backed LAN game,
// appending path (leading '/' added when needed). IPv6 zone identifiers are
// percent-encoded per RFC 6874. It returns "" when Addr() is empty, path
// contains control characters or invalid UTF-8, or EffectiveTransport is neither
// TransportWebSocket nor TransportWebSocketTLS.
func (g Game) WebSocketURL(path string) string {
	if g.Port < 1 || g.Port > 65535 {
		return ""
	}
	host := sanitizeHost(g.Address)
	if host == "" {
		return ""
	}
	var scheme string
	switch g.EffectiveTransport() {
	case TransportWebSocket:
		scheme = "ws"
	case TransportWebSocketTLS:
		scheme = "wss"
	default:
		return ""
	}
	if !utf8.ValidString(path) {
		return ""
	}
	for i := range len(path) {
		if path[i] < 0x20 || path[i] == 0x7f {
			return ""
		}
	}
	if path != "" && !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	u := url.URL{
		Scheme: scheme,
		Host:   net.JoinHostPort(host, strconv.Itoa(g.Port)),
		Path:   path,
	}
	return u.String()
}

// Clone returns a deep copy of g with an independent Info map.
func (g Game) Clone() Game {
	if g.Info != nil {
		g.Info = maps.Clone(g.Info)
	}
	return g
}

// Equal reports whether g and other describe the same game advertisement.
func (g Game) Equal(other Game) bool {
	return g.Name == other.Name &&
		strings.EqualFold(g.Type, other.Type) &&
		g.Address == other.Address &&
		g.Version == other.Version &&
		g.Port == other.Port &&
		g.EffectiveTransport() == other.EffectiveTransport() &&
		g.Players == other.Players &&
		g.Capacity == other.Capacity &&
		g.Password == other.Password &&
		g.State == other.State &&
		maps.Equal(g.Info, other.Info)
}

// Validate checks a game advertisement against DNS-SD service type, name, port,
// player count, transport, and RFC 6763 TXT record constraints.
func (g Game) Validate() error {
	if g.Name == "" || len(g.Name) > MaxNameBytes || !validTXTValue(g.Name) {
		return fmt.Errorf("lan: invalid game advertisement")
	}
	if _, err := normalizeServiceType(g.Type); err != nil {
		return fmt.Errorf("lan: invalid game advertisement: %w", err)
	}
	if g.Port < 1 || g.Port > 65535 {
		return fmt.Errorf("lan: invalid game advertisement")
	}
	if g.Transport != "" && !g.Transport.Valid() {
		return fmt.Errorf("lan: unsupported transport %q", g.Transport)
	}
	if g.Players < 0 || g.Capacity < 0 || (g.Capacity > 0 && g.Players > g.Capacity) {
		return fmt.Errorf("lan: invalid player counts")
	}
	if !validTXTValue(g.Version) || !validTXTValue(g.State) {
		return fmt.Errorf("lan: invalid TXT value")
	}
	if len(g.Info) > MaxInfoKeys {
		return fmt.Errorf("lan: too many Info keys (%d > %d)", len(g.Info), MaxInfoKeys)
	}
	seen := make(map[string]bool, len(g.Info))
	for _, k := range slices.Sorted(maps.Keys(g.Info)) {
		if !validTXTKey(k) {
			return fmt.Errorf("lan: invalid TXT key %q", k)
		}
		lower := strings.ToLower(k)
		if isReservedTXTKey(lower) {
			return fmt.Errorf("lan: Info key %q collides with reserved TXT key", k)
		}
		if seen[lower] {
			return fmt.Errorf("lan: duplicate TXT key %q", k)
		}
		seen[lower] = true
		if !validTXTValue(g.Info[k]) {
			return fmt.Errorf("lan: invalid TXT value for key %q", k)
		}
	}
	if _, err := encodeTXTMap(g.TXT()); err != nil {
		return err
	}
	return nil
}

// TXT returns the deterministic DNS-SD TXT attribute map for g. Reserved keys
// ("name", "version", "players", "password", "transport", and optional "state")
// are always populated from g's structured fields; custom Info keys are
// normalized to lowercase and included alongside them.
func (g Game) TXT() map[string]string {
	out := make(map[string]string, 6+len(g.Info))
	for _, k := range slices.Sorted(maps.Keys(g.Info)) {
		if !validTXTKey(k) {
			continue
		}
		lower := strings.ToLower(k)
		if isReservedTXTKey(lower) {
			continue
		}
		if _, exists := out[lower]; !exists {
			out[lower] = g.Info[k]
		}
	}
	out[txtKeyName] = g.Name
	out[txtKeyVersion] = g.Version
	out[txtKeyPlayers] = fmt.Sprintf("%d/%d", g.Players, g.Capacity)
	out[txtKeyPassword] = strconv.FormatBool(g.Password)
	if tr := g.EffectiveTransport(); tr != "" {
		out[txtKeyTransport] = string(tr)
	}
	if g.State != "" {
		out[txtKeyState] = g.State
	}
	return out
}

// EncodeTXT validates g and encodes its TXT attributes into deterministic
// RFC 6763 length-prefixed wire bytes sorted by lowercase key.
func (g Game) EncodeTXT() ([]byte, error) {
	if err := g.Validate(); err != nil {
		return nil, err
	}
	return encodeTXTMap(g.TXT())
}

// LocalService validates g and converts it into a core.LocalService ready for
// NSGo's Scope.AdvertiseService.
func (g Game) LocalService() (core.LocalService, error) {
	if err := g.Validate(); err != nil {
		return core.LocalService{}, err
	}
	typ, err := normalizeServiceType(g.Type)
	if err != nil {
		return core.LocalService{}, err
	}
	return core.LocalService{
		Name: g.Name,
		Type: typ,
		Port: g.Port,
		TXT:  g.TXT(),
	}, nil
}

func encodeTXTMap(records map[string]string) ([]byte, error) {
	var data []byte
	seen := make(map[string]bool, len(records))
	for _, key := range slices.Sorted(maps.Keys(records)) {
		if !validTXTKey(key) {
			return nil, fmt.Errorf("lan: invalid TXT key %q", key)
		}
		lower := strings.ToLower(key)
		if seen[lower] {
			return nil, fmt.Errorf("lan: duplicate TXT key %q", key)
		}
		seen[lower] = true
		val := records[key]
		if !validTXTValue(val) {
			return nil, fmt.Errorf("lan: invalid TXT value for key %q", key)
		}
		size := len(lower) + 1 + len(val)
		if size > MaxTXTEntryBytes {
			return nil, fmt.Errorf("lan: TXT entry %q exceeds %d bytes", lower, MaxTXTEntryBytes)
		}
		if len(data)+1+size > MaxTXTBytes {
			return nil, fmt.Errorf("lan: TXT record exceeds %d bytes", MaxTXTBytes)
		}
		data = append(data, byte(size))
		data = append(data, lower...)
		data = append(data, '=')
		data = append(data, val...)
	}
	return data, nil
}

// DecodeTXT parses RFC 6763 length-prefixed TXT wire bytes into a lowercase-key
// map, preserving the first value for each key (RFC 6763 §6.4). Malformed or
// non-UTF-8 entries are skipped safely; truncated length prefixes or records
// exceeding MaxTXTBytes return an error.
func DecodeTXT(data []byte) (map[string]string, error) {
	if len(data) > MaxTXTBytes {
		return nil, fmt.Errorf("lan: TXT record exceeds %d bytes", MaxTXTBytes)
	}
	var out map[string]string
	infoKeys := 0
	rem := data
	for len(rem) > 0 {
		size := int(rem[0])
		rem = rem[1:]
		if len(rem) < size {
			return nil, fmt.Errorf("lan: truncated TXT entry")
		}
		entry := rem[:size]
		rem = rem[size:]
		if size == 0 {
			continue
		}
		key, val, hasEq := strings.Cut(string(entry), "=")
		if !hasEq || !validTXTKey(key) || !validTXTValue(val) {
			continue
		}
		lower := strings.ToLower(key)
		if out != nil {
			if _, seen := out[lower]; seen {
				continue
			}
		}
		reserved := isReservedTXTKey(lower)
		if !reserved {
			if infoKeys >= MaxInfoKeys {
				continue
			}
			infoKeys++
		}
		if out == nil {
			out = make(map[string]string)
		}
		out[lower] = val
	}
	return out, nil
}

// ParseTXT decodes an untrusted TXT attribute map into a Game's metadata fields.
// Malformed values are safely ignored or clamped to zero values, keys are
// normalized to lowercase in deterministic order, and custom Info entries are
// bounded by MaxInfoKeys and MaxTXTEntryBytes.
func ParseTXT(txt map[string]string) Game {
	var g Game
	if len(txt) == 0 {
		return g
	}
	// Process keys in sorted order so case-insensitive duplicates resolve deterministically.
	seen := make(map[string]bool, min(len(txt), MaxInfoKeys+6))
	for _, rawKey := range slices.Sorted(maps.Keys(txt)) {
		if !validTXTKey(rawKey) {
			continue
		}
		key := strings.ToLower(rawKey)
		if seen[key] {
			continue
		}
		if !isReservedTXTKey(key) && len(g.Info) >= MaxInfoKeys {
			continue
		}
		val := txt[rawKey]
		if !validTXTValue(val) || len(key)+1+len(val) > MaxTXTEntryBytes {
			continue
		}
		seen[key] = true
		switch key {
		case txtKeyName:
			if len(val) <= MaxNameBytes {
				g.Name = val
			}
		case txtKeyVersion:
			g.Version = val
		case txtKeyPlayers:
			if p, c, ok := parsePlayers(val); ok {
				g.Players = p
				g.Capacity = c
			}
		case txtKeyPassword:
			g.Password = val == "true"
		case txtKeyTransport:
			tr := Transport(strings.ToLower(val))
			if tr.Valid() {
				g.Transport = tr
			}
		case txtKeyState:
			g.State = val
		default:
			if g.Info == nil {
				g.Info = make(map[string]string)
			}
			g.Info[key] = val
		}
	}
	return g
}

// FromService converts a discovered NSGo core.LocalService into a Game record,
// safely handling missing or malformed TXT fields.
func FromService(service core.LocalService) Game {
	g := ParseTXT(service.TXT)
	g.Type = strings.ToLower(strings.TrimSpace(service.Type))
	if g.Name == "" {
		g.Name = sanitizeName(service.Name)
	}
	g.Address = sanitizeHost(service.Host)
	if service.Port >= 1 && service.Port <= 65535 {
		g.Port = service.Port
	}
	if g.Transport == "" {
		g.Transport = g.EffectiveTransport()
	}
	return g
}

func parsePlayers(raw string) (players, capacity int, ok bool) {
	pStr, cStr, found := strings.Cut(raw, "/")
	if !found || pStr == "" || cStr == "" {
		return 0, 0, false
	}
	p, err := strconv.Atoi(pStr)
	if err != nil || p < 0 {
		return 0, 0, false
	}
	c, err := strconv.Atoi(cStr)
	if err != nil || c < 0 {
		return 0, 0, false
	}
	if c > 0 && p > c {
		return 0, 0, false
	}
	return p, c, true
}

func sanitizeHost(raw string) string {
	if raw == "" || len(raw) > 255 || !utf8.ValidString(raw) {
		return ""
	}
	if strings.HasPrefix(raw, "[") && strings.HasSuffix(raw, "]") {
		inner := raw[1 : len(raw)-1]
		if ip, err := netip.ParseAddr(inner); err == nil && ip.Is6() && validIPv6Zone(ip.Zone()) {
			return inner
		}
		return ""
	}
	if ip, err := netip.ParseAddr(raw); err == nil {
		if ip.Is6() && !validIPv6Zone(ip.Zone()) {
			return ""
		}
		return raw
	}
	for _, r := range raw {
		if r <= 0x20 || r == 0x7f || unicode.IsSpace(r) {
			return ""
		}
		switch r {
		case '/', '?', '#', '@', ':', '[', ']', '\\', '%':
			return ""
		}
	}
	trimmed := strings.TrimSuffix(raw, ".")
	if trimmed == "" {
		return ""
	}
	for label := range strings.SplitSeq(trimmed, ".") {
		if label == "" {
			return ""
		}
	}
	return raw
}

func validIPv6Zone(zone string) bool {
	for i := range len(zone) {
		c := zone[i]
		ok := (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			c == '-' || c == '.' || c == '_' || c == '~'
		if !ok {
			return false
		}
	}
	return true
}

func sanitizeName(raw string) string {
	if raw == "" || !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
		return ""
	}
	if len(raw) <= MaxNameBytes {
		return raw
	}
	// Truncate cleanly on a UTF-8 rune boundary.
	n := 0
	for i := range raw {
		if i > MaxNameBytes {
			break
		}
		n = i
	}
	return raw[:n]
}

func validTXTKey(key string) bool {
	if key == "" {
		return false
	}
	for i := range len(key) {
		if key[i] < 0x20 || key[i] > 0x7e || key[i] == '=' {
			return false
		}
	}
	return true
}

func validTXTValue(val string) bool {
	return utf8.ValidString(val) && !strings.ContainsRune(val, 0)
}

func normalizeServiceType(raw string) (string, error) {
	typ := strings.ToLower(strings.TrimSpace(raw))
	label, transport, ok := strings.Cut(typ, ".")
	if ok && (transport == "_tcp" || transport == "_udp") && len(label) >= 2 && len(label) <= 16 && label[0] == '_' {
		name := label[1:]
		letter := false
		valid := name[0] != '-' && name[len(name)-1] != '-' && !strings.Contains(name, "--")
		for _, c := range name {
			alpha := c >= 'a' && c <= 'z'
			letter = letter || alpha
			valid = valid && (alpha || (c >= '0' && c <= '9') || c == '-')
		}
		if letter && valid {
			return typ, nil
		}
	}
	return "", fmt.Errorf("invalid DNS-SD service type %q", raw)
}

// Event reports a discovered LAN game, its removal from the network, or a
// browse failure.
type Event struct {
	Game    Game
	Removed bool
	Err     error
}

// discoveryHost abstracts NSGo's core.Scope discovery methods for testing.
type discoveryHost interface {
	AdvertiseService(service core.LocalService, onError func(error)) (stop func(), err error)
	BrowseServices(serviceType string, found func(core.ServiceEvent)) (stop func(), err error)
}

// Advertisement is a live DNS-SD advertisement for a LAN game.
//
// Call Update, SetPlayers, or SetLobby on the engine goroutine whenever player
// count or lobby state changes to republish the TXT record. Call Stop on the
// engine goroutine to withdraw the advertisement; disposing the owning
// core.Scope also stops it automatically.
type Advertisement struct {
	host    discoveryHost
	onError func(error)

	mu      sync.Mutex
	stopped bool
	gen     uint64
	game    Game
	svc     core.LocalService
	stopFn  func()
}

// Advertise validates game and publishes it on the local network using DNS-SD
// while cx is alive. On web targets (js/wasm) or platforms without DNS-SD
// support it returns ErrDiscoveryUnavailable.
func Advertise(cx *core.Scope, game Game) (*Advertisement, error) {
	return AdvertiseWith(cx, game, nil)
}

// AdvertiseWith is Advertise with an asynchronous platform error callback
// invoked on the engine goroutine if publishing later fails.
func AdvertiseWith(cx *core.Scope, game Game, onError func(error)) (*Advertisement, error) {
	host, err := scopeDiscoveryHost(cx)
	if err != nil {
		return nil, err
	}
	return advertiseOn(host, game, onError)
}

func advertiseOn(host discoveryHost, game Game, onError func(error)) (*Advertisement, error) {
	if host == nil {
		return nil, ErrDiscoveryUnavailable
	}
	svc, err := game.LocalService()
	if err != nil {
		return nil, err
	}
	adv := &Advertisement{
		host:    host,
		onError: onError,
		gen:     1,
		game:    game.Clone(),
		svc:     svc,
	}
	adv.game.Type = svc.Type
	adv.game.Transport = game.EffectiveTransport()
	gen := adv.gen
	stopFn, err := host.AdvertiseService(svc, func(e error) {
		adv.handleError(gen, e)
	})
	if err != nil {
		return nil, err
	}
	adv.stopFn = stopFn
	return adv, nil
}

func (a *Advertisement) handleError(gen uint64, err error) {
	if err == nil {
		return
	}
	a.mu.Lock()
	active := !a.stopped && a.gen == gen
	cb := a.onError
	a.mu.Unlock()
	if active && cb != nil {
		cb(err)
	}
}

// Game returns a deep copy of the currently advertised game record.
func (a *Advertisement) Game() Game {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.game.Clone()
}

// Update validates game and refreshes the DNS-SD advertisement when any
// published field (name, type, port, or TXT attributes) has changed. If game
// fails validation, the existing advertisement remains active unchanged.
// Calling Update after Stop returns ErrAdvertisementStopped.
func (a *Advertisement) Update(game Game) error {
	svc, err := game.LocalService()
	if err != nil {
		return err
	}

	a.mu.Lock()
	if a.stopped {
		a.mu.Unlock()
		return ErrAdvertisementStopped
	}
	if localServicesEqual(a.svc, svc) {
		a.game = game.Clone()
		a.game.Type = svc.Type
		a.game.Transport = game.EffectiveTransport()
		a.mu.Unlock()
		return nil
	}
	oldStop := a.stopFn
	a.stopFn = nil
	a.gen++
	gen := a.gen
	host := a.host
	a.mu.Unlock()

	if oldStop != nil {
		oldStop()
	}

	newStop, err := host.AdvertiseService(svc, func(e error) {
		a.handleError(gen, e)
	})
	if err != nil {
		a.mu.Lock()
		if a.gen == gen {
			a.stopped = true
			a.gen++
		}
		a.mu.Unlock()
		return err
	}

	a.mu.Lock()
	if a.stopped {
		a.mu.Unlock()
		if newStop != nil {
			newStop()
		}
		return ErrAdvertisementStopped
	}
	if a.gen != gen {
		a.mu.Unlock()
		if newStop != nil {
			newStop()
		}
		return nil
	}
	a.stopFn = newStop
	a.svc = svc
	a.game = game.Clone()
	a.game.Type = svc.Type
	a.game.Transport = game.EffectiveTransport()
	a.mu.Unlock()
	return nil
}

// SetPlayers updates the advertised player count and refreshes the TXT record.
func (a *Advertisement) SetPlayers(players int) error {
	g := a.Game()
	g.Players = players
	return a.Update(g)
}

// SetLobby updates lobby state fields (state, player counts, password flag, and
// extra Info settings) and refreshes the TXT record.
func (a *Advertisement) SetLobby(state string, players, capacity int, password bool, info map[string]string) error {
	g := a.Game()
	g.State = state
	g.Players = players
	g.Capacity = capacity
	g.Password = password
	if info != nil {
		g.Info = maps.Clone(info)
	} else {
		g.Info = nil
	}
	return a.Update(g)
}

// Stop withdraws the DNS-SD advertisement. It is safe to call more than once.
func (a *Advertisement) Stop() {
	a.mu.Lock()
	if a.stopped {
		a.mu.Unlock()
		return
	}
	a.stopped = true
	a.gen++
	stopFn := a.stopFn
	a.stopFn = nil
	a.mu.Unlock()

	if stopFn != nil {
		stopFn()
	}
}

func localServicesEqual(a, b core.LocalService) bool {
	return a.Name == b.Name &&
		a.Type == b.Type &&
		a.Port == b.Port &&
		maps.Equal(a.TXT, b.TXT)
}

// Browse watches the local network for games advertised under serviceType (such
// as "_mygame._udp" or "_mygame._tcp") and delivers parsed Event values on the
// engine goroutine. Call stop on the engine goroutine to end browsing;
// disposing cx also stops it. On web targets (js/wasm) or platforms without
// DNS-SD support it returns ErrDiscoveryUnavailable.
func Browse(cx *core.Scope, serviceType string, onEvent func(Event)) (stop func(), err error) {
	host, err := scopeDiscoveryHost(cx)
	if err != nil {
		return nil, err
	}
	return browseOn(host, serviceType, onEvent)
}

func browseOn(host discoveryHost, serviceType string, onEvent func(Event)) (stop func(), err error) {
	if host == nil {
		return nil, ErrDiscoveryUnavailable
	}
	typ, err := normalizeServiceType(serviceType)
	if err != nil {
		return nil, fmt.Errorf("lan: %w", err)
	}
	var stopped atomic.Bool
	rawStop, err := host.BrowseServices(typ, func(se core.ServiceEvent) {
		if stopped.Load() || onEvent == nil {
			return
		}
		if se.Err != nil {
			onEvent(Event{Err: se.Err})
			return
		}
		svc := se.Service
		if svc.Type == "" {
			svc.Type = typ
		}
		onEvent(Event{
			Game:    FromService(svc),
			Removed: se.Removed,
		})
	})
	if err != nil {
		return nil, err
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			stopped.Store(true)
			if rawStop != nil {
				rawStop()
			}
		})
	}, nil
}
