package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.yaml.in/yaml/v3"
)

// coopYAML is the room rules and tuning: the tick rate, the room size, the rejoin grace period, the revive and respawn times, the arena with its spawn points, and the shared objective.
//
//go:embed coop.yaml
var coopYAML []byte

// Coop is the parsed coop.yaml.
var Coop = mustParseCoopConfig(coopYAML)

// coopConfigVersion is the only version of coop.yaml this template reads.
const coopConfigVersion = 1

// CoopConfig is the schema of coop.yaml. Distances are in arena units, the same units as the arena's size.
type CoopConfig struct {
	// Version is the schema version, coopConfigVersion.
	Version int `yaml:"version"`
	// TickRate is the authoritative server's fixed steps per second.
	TickRate int `yaml:"tickRate"`
	// MaxPlayers is the room size, from one to four.
	MaxPlayers int `yaml:"maxPlayers"`
	// RejoinGrace is how long a player who left keeps their place and state in the room.
	RejoinGrace time.Duration `yaml:"rejoinGrace"`
	// ReviveTicks is how many consecutive ticks a standing, connected teammate within ReviveRadius takes to revive a downed player.
	ReviveTicks int `yaml:"reviveTicks"`
	// ReviveRadius is how near a standing teammate must be to revive a downed player.
	ReviveRadius float64 `yaml:"reviveRadius"`
	// RespawnTicks is how many consecutive ticks a downed player with no standing, connected teammate waits to get up alone at their spawn point.
	RespawnTicks int `yaml:"respawnTicks"`
	// MoveSpeed is how far a standing player moves in a second.
	MoveSpeed float64 `yaml:"moveSpeed"`
	// Arena is the size of the room's playing field, whose top left corner is at 0, 0.
	Arena Size `yaml:"arena"`
	// Spawns are where players start and get up alone, one for each seat: at least MaxPlayers of them, inside the arena.
	Spawns []Point `yaml:"spawns"`
	// Objective is the room's shared objective.
	Objective Objective `yaml:"objective"`
}

// Point is a position in the arena, written [x, y] in coop.yaml.
type Point struct {
	X, Y float64
}

// MarshalYAML writes p as [x, y].
func (p Point) MarshalYAML() (any, error) {
	num := func(f float64) *yaml.Node {
		return &yaml.Node{Kind: yaml.ScalarNode, Value: strconv.FormatFloat(f, 'g', -1, 64)}
	}
	return &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle, Content: []*yaml.Node{num(p.X), num(p.Y)}}, nil
}

// UnmarshalYAML reads p from [x, y], refusing any other number of values.
func (p *Point) UnmarshalYAML(n *yaml.Node) error {
	var xy []float64
	if err := n.Decode(&xy); err != nil {
		return err
	}
	if len(xy) != 2 {
		return fmt.Errorf("line %d: a point is [x, y], not %d numbers", n.Line, len(xy))
	}
	p.X, p.Y = xy[0], xy[1]
	return nil
}

// Size is the width and height of the arena.
type Size struct {
	Width  float64 `yaml:"width"`
	Height float64 `yaml:"height"`
}

// Objective is a circle in the arena that the room clears together: every tick with a standing, connected player inside it charges it by one, and it is cleared once charged HoldTicks times. Ticks with no one inside keep the charge.
type Objective struct {
	// At is the circle's center.
	At     Point   `yaml:"at"`
	Radius float64 `yaml:"radius"`
	// HoldTicks is the charge that clears the objective.
	HoldTicks int `yaml:"holdTicks"`
}

// Validate reports the first value of c that is out of range.
func (c CoopConfig) Validate() error {
	switch {
	case c.Version != coopConfigVersion:
		return fmt.Errorf("coop: version %d, want %d", c.Version, coopConfigVersion)
	case c.TickRate <= 0:
		return fmt.Errorf("coop: tickRate %d is not positive", c.TickRate)
	case c.MaxPlayers < 1 || c.MaxPlayers > 4:
		return fmt.Errorf("coop: maxPlayers %d is not from 1 to 4", c.MaxPlayers)
	case c.GraceTicks() < 1:
		return fmt.Errorf("coop: rejoinGrace %s is shorter than one tick", c.RejoinGrace)
	case c.ReviveTicks <= 0:
		return fmt.Errorf("coop: reviveTicks %d is not positive", c.ReviveTicks)
	case !inRange(c.ReviveRadius):
		return fmt.Errorf("coop: reviveRadius %g is not a positive, finite distance", c.ReviveRadius)
	case c.RespawnTicks <= 0:
		return fmt.Errorf("coop: respawnTicks %d is not positive", c.RespawnTicks)
	case !inRange(c.MoveSpeed):
		return fmt.Errorf("coop: moveSpeed %g is not a positive, finite speed", c.MoveSpeed)
	case !inRange(c.Arena.Width) || !inRange(c.Arena.Height):
		return fmt.Errorf("coop: arena %gx%g is not a positive, finite size", c.Arena.Width, c.Arena.Height)
	case len(c.Spawns) < c.MaxPlayers:
		return fmt.Errorf("coop: %d spawns for %d players", len(c.Spawns), c.MaxPlayers)
	case !inRange(c.Objective.Radius):
		return fmt.Errorf("coop: objective radius %g is not a positive, finite distance", c.Objective.Radius)
	case c.Objective.HoldTicks <= 0:
		return fmt.Errorf("coop: objective holdTicks %d is not positive", c.Objective.HoldTicks)
	case !c.inArena(c.Objective.At):
		return fmt.Errorf("coop: objective at %g, %g is outside the arena", c.Objective.At.X, c.Objective.At.Y)
	}
	for i, p := range c.Spawns {
		if !c.inArena(p) {
			return fmt.Errorf("coop: spawn %d at %g, %g is outside the arena", i, p.X, p.Y)
		}
	}
	return nil
}

// inRange reports whether f is a positive number a View can carry, as positions travel as float32: an infinite speed would move a player to NaN, and a larger arena would put them at an infinite position the client refuses.
func inRange(f float64) bool { return f > 0 && f <= math.MaxFloat32 }

// inArena reports whether p is inside the arena, its edges included.
func (c CoopConfig) inArena(p Point) bool {
	return p.X >= 0 && p.X <= c.Arena.Width && p.Y >= 0 && p.Y <= c.Arena.Height
}

// GraceTicks is RejoinGrace in whole ticks.
func (c CoopConfig) GraceTicks() uint64 {
	if c.RejoinGrace <= 0 || c.TickRate <= 0 {
		return 0
	}
	return uint64(c.RejoinGrace * time.Duration(c.TickRate) / time.Second)
}

// ParseCoopConfig reads a coop.yaml document, refusing unknown fields, a second document and out-of-range values.
func ParseCoopConfig(data []byte) (CoopConfig, error) {
	var c CoopConfig
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return CoopConfig{}, fmt.Errorf("coop: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return CoopConfig{}, errors.New("coop: more than one YAML document")
	}
	if err := c.Validate(); err != nil {
		return CoopConfig{}, err
	}
	return c, nil
}

// EncodeCoopConfig writes c as coop.yaml, with its fields in schema order and two-space indents, so that parsing and encoding the file changes nothing.
func EncodeCoopConfig(c CoopConfig) ([]byte, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(c); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func mustParseCoopConfig(data []byte) CoopConfig {
	c, err := ParseCoopConfig(data)
	if err != nil {
		panic(err)
	}
	return c
}

// RoomCode derives a short, upper-case room code from seed, such as a server's room counter.
func RoomCode(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	return strings.ToUpper(hex.EncodeToString(sum[:])[:6])
}

// InviteLink adds the room code to base as its room query parameter, keeping base's other parameters.
func InviteLink(base, code string) (string, error) {
	u, err := url.Parse(base)
	if err != nil {
		return "", fmt.Errorf("coop: invite base %q: %w", base, err)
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
	code := u.Query().Get("room")
	return code, code != ""
}

// Errors the Server returns.
var (
	ErrRoomExists   = errors.New("coop: room exists")
	ErrUnknownRoom  = errors.New("coop: no room with that code")
	ErrRoomFull     = errors.New("coop: room full")
	ErrInRoom       = errors.New("coop: player already in the room")
	ErrNotInRoom    = errors.New("coop: player not in the room")
	ErrConnected    = errors.New("coop: player is connected")
	ErrNotConnected = errors.New("coop: player is not connected")
	ErrGraceOver    = errors.New("coop: rejoin grace period over")
)

// Input is the directions a player holds, which the server moves them by on every tick while they stand. Opposite directions cancel out.
type Input uint8

// The directions of an Input.
const (
	MoveLeft Input = 1 << iota
	MoveRight
	MoveUp
	MoveDown

	// inputMask is every direction an Input has.
	inputMask = MoveLeft | MoveRight | MoveUp | MoveDown
)

// Player is one player's state in a room.
type Player struct {
	ID        string
	Connected bool
	Downed    bool
	// Spawn is the index in CoopConfig.Spawns of the player's spawn point, the lowest one free when they joined.
	Spawn int
	// Pos is where the player is in the arena.
	Pos Point
	// Input is the directions the player last sent; it is cleared when they leave.
	Input Input
	// LeftAt is the room tick at which the player left, while not Connected.
	LeftAt          uint64
	ReviveProgress  int
	RespawnProgress int
}

// RoomState is a copy of a room's state, with its players sorted by ID.
type RoomState struct {
	Code    string
	Tick    uint64
	Players []Player
	// Charge is the shared objective's charge, up to its HoldTicks.
	Charge int
	// Cleared is whether the room has cleared its objective.
	Cleared bool
}

// Player returns the player id of the room, and whether it is in the room.
func (r RoomState) Player(id string) (Player, bool) {
	i := slices.IndexFunc(r.Players, func(p Player) bool { return p.ID == id })
	if i < 0 {
		return Player{}, false
	}
	return r.Players[i], true
}

type room struct {
	code    string
	tick    uint64
	players map[string]*Player
	charge  int
	cleared bool
}

// Server is the authoritative co-op rules for any number of rooms, advanced one fixed tick at a time. It is safe for concurrent use.
type Server struct {
	mu    sync.Mutex
	cfg   CoopConfig
	rooms map[string]*room
}

// NewServer returns a Server with no rooms.
func NewServer(cfg CoopConfig) (*Server, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &Server{cfg: cfg, rooms: make(map[string]*room)}, nil
}

// CreateRoom opens an empty room with code.
func (s *Server) CreateRoom(code string) error {
	if code == "" {
		return errors.New("coop: empty room code")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rooms[code] != nil {
		return ErrRoomExists
	}
	s.rooms[code] = &room{code: code, players: map[string]*Player{}}
	return nil
}

// Join adds the new player id to the room with code, at the lowest spawn point no other player in the room has. A player who left and is still in the grace period uses Rejoin instead.
func (s *Server) Join(code, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.rooms[code]
	switch {
	case r == nil:
		return ErrUnknownRoom
	case r.players[id] != nil:
		return ErrInRoom
	case len(r.players) >= s.cfg.MaxPlayers:
		return ErrRoomFull
	}
	// The room has fewer players than seats, and at least as many spawn points as seats, so one is free.
	used := make([]bool, len(s.cfg.Spawns))
	for _, p := range r.players {
		used[p.Spawn] = true
	}
	spawn := slices.Index(used, false)
	r.players[id] = &Player{ID: id, Connected: true, Spawn: spawn, Pos: s.cfg.Spawns[spawn]}
	return nil
}

// Leave disconnects player id, who keeps their place and state for the grace period, and lets go of their input.
func (s *Server) Leave(code, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.player(code, id)
	if err != nil {
		return err
	}
	if p.Connected {
		p.Connected, p.LeftAt = false, s.rooms[code].tick
		p.ReviveProgress, p.RespawnProgress = 0, 0
		p.Input = 0
	}
	return nil
}

// Remove takes player id out of the room at once, without a grace period, as when the player leaves on purpose. A room with no players left is closed.
func (s *Server) Remove(code, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.player(code, id); err != nil {
		return err
	}
	r := s.rooms[code]
	delete(r.players, id)
	if len(r.players) == 0 {
		delete(s.rooms, code)
	}
	return nil
}

// Rejoin reconnects player id, who left within the grace period, with the state they left with.
func (s *Server) Rejoin(code, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.player(code, id)
	switch {
	case err != nil:
		return err
	case p.Connected:
		return ErrConnected
	case s.rooms[code].tick-p.LeftAt > s.cfg.GraceTicks():
		return ErrGraceOver
	}
	p.Connected = true
	return nil
}

// SetInput sets the directions connected player id holds, which move them from the next tick on.
func (s *Server) SetInput(code, id string, in Input) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.player(code, id)
	switch {
	case err != nil:
		return err
	case !p.Connected:
		return ErrNotConnected
	}
	p.Input = in & inputMask
	return nil
}

// Down marks player id as downed, as the game's rules do when the player's health runs out.
func (s *Server) Down(code, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.player(code, id)
	if err != nil {
		return err
	}
	if !p.Downed {
		p.Downed, p.ReviveProgress, p.RespawnProgress = true, 0, 0
	}
	return nil
}

// Tick advances the room with code by one fixed step and returns the IDs of the players whose grace period ran out, in order. In turn, it removes those players, closing a room no one is left in; moves every connected, standing player by their input, within the arena; advances every connected, downed player toward a revive while a standing teammate is within reviveRadius, or toward getting up alone at their spawn point while no teammate is standing, and holds them while teammates stand but none is near; and charges the objective while a standing player is inside it.
//
// Who stands where is decided once, after moving and before anyone gets up this tick, so that the result does not depend on the order players are visited in.
func (s *Server) Tick(code string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.rooms[code]
	if r == nil {
		return nil, ErrUnknownRoom
	}
	r.tick++
	var expired []string
	for id, p := range r.players {
		if !p.Connected && r.tick-p.LeftAt > s.cfg.GraceTicks() {
			expired = append(expired, id)
		}
	}
	slices.Sort(expired)
	for _, id := range expired {
		delete(r.players, id)
	}
	if len(r.players) == 0 {
		delete(s.rooms, code)
		return expired, nil
	}

	step := s.cfg.MoveSpeed / float64(s.cfg.TickRate)
	var standing []Point
	for _, p := range r.players {
		if !p.Connected || p.Downed {
			continue
		}
		p.Pos = s.move(p.Pos, p.Input, step)
		standing = append(standing, p.Pos)
	}

	for _, p := range r.players {
		if !p.Connected || !p.Downed {
			continue
		}
		near := slices.ContainsFunc(standing, func(q Point) bool { return within(p.Pos, q, s.cfg.ReviveRadius) })
		switch {
		case near:
			p.RespawnProgress = 0
			p.ReviveProgress++
			if p.ReviveProgress >= s.cfg.ReviveTicks {
				p.Downed, p.ReviveProgress = false, 0
			}
		case len(standing) == 0:
			p.ReviveProgress = 0
			p.RespawnProgress++
			if p.RespawnProgress >= s.cfg.RespawnTicks {
				p.Downed, p.RespawnProgress = false, 0
				p.Pos = s.cfg.Spawns[p.Spawn]
			}
		default:
			p.ReviveProgress, p.RespawnProgress = 0, 0
		}
	}

	o := s.cfg.Objective
	if !r.cleared && slices.ContainsFunc(standing, func(q Point) bool { return within(o.At, q, o.Radius) }) {
		r.charge++
		r.cleared = r.charge >= o.HoldTicks
	}
	return expired, nil
}

// move returns p moved step along the directions in, at the same speed diagonally, and kept inside the arena.
func (s *Server) move(p Point, in Input, step float64) Point {
	var dx, dy float64
	if in&MoveLeft != 0 {
		dx--
	}
	if in&MoveRight != 0 {
		dx++
	}
	if in&MoveUp != 0 {
		dy--
	}
	if in&MoveDown != 0 {
		dy++
	}
	if dx != 0 && dy != 0 {
		dx, dy = dx*math.Sqrt2/2, dy*math.Sqrt2/2
	}
	return Point{
		X: min(max(p.X+dx*step, 0), s.cfg.Arena.Width),
		Y: min(max(p.Y+dy*step, 0), s.cfg.Arena.Height),
	}
}

// within reports whether a and b are at most r apart.
func within(a, b Point, r float64) bool {
	dx, dy := a.X-b.X, a.Y-b.Y
	return dx*dx+dy*dy <= r*r
}

// Room returns a copy of the state of the room with code, and whether it is open.
func (s *Server) Room(code string) (RoomState, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.rooms[code]
	if r == nil {
		return RoomState{}, false
	}
	st := RoomState{Code: r.code, Tick: r.tick, Players: make([]Player, 0, len(r.players)), Charge: r.charge, Cleared: r.cleared}
	for _, p := range r.players {
		st.Players = append(st.Players, *p)
	}
	slices.SortFunc(st.Players, func(a, b Player) int { return strings.Compare(a.ID, b.ID) })
	return st, true
}

// player returns player id of the room with code; s.mu is held.
func (s *Server) player(code, id string) (*Player, error) {
	r := s.rooms[code]
	if r == nil {
		return nil, ErrUnknownRoom
	}
	p := r.players[id]
	if p == nil {
		return nil, ErrNotInRoom
	}
	return p, nil
}
