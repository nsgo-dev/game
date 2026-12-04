package lagcomp

import (
	"cmp"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/online/netplay"
	"github.com/nsgo-dev/game/pkg/physics"
	"github.com/nsgo-dev/game/pkg/physics3d"
	"github.com/nsgo-dev/nsgo/core"
)

// Re-export the netplay identity types used by the compensator.
// PeerID identifies a connected peer.
type PeerID = netplay.PeerID

// EntityID identifies a replicated entity.
type EntityID = netplay.EntityID

// DefaultLagCompensationTicks is the default amount of server history retained.
const DefaultLagCompensationTicks = 32

// LagCompensationConfig controls the bounded history used by a LagCompensator.
type LagCompensationConfig struct {
	// MaxTicks is the number of server ticks retained. Values <= 0 use the default.
	MaxTicks int
}

// HitVolume2D is a collision shape associated with a replicated entity.
type HitVolume2D struct {
	Entity EntityID
	Shape  physics.Shape
}

// HitVolume3D is a collision shape associated with a replicated entity.
type HitVolume3D struct {
	Entity EntityID
	Shape  physics3d.Shape
}

type lagSnapshot struct {
	tick  uint32
	two   []HitVolume2D
	three []HitVolume3D
}

// LagRewind reports the actual point in history used by a query.
type LagRewind struct {
	RequestedTick uint32
	Tick          uint32
	Alpha         float32
	Clamped       bool
}

// LagHit2D is a rewound 2D ray hit.
type LagHit2D struct {
	Entity EntityID
	Hit    physics.RaycastHit
}

// LagOverlap2D is a rewound 2D overlap hit.
type LagOverlap2D struct {
	Entity  EntityID
	Contact physics.Contact
}

// LagHit3D is a rewound 3D ray hit.
type LagHit3D struct {
	Entity EntityID
	Hit    physics3d.RaycastHit
}

// LagOverlap3D is a rewound 3D overlap hit.
type LagOverlap3D struct {
	Entity  EntityID
	Contact physics3d.Contact
}

// LagCompensator stores recent server hit volumes and answers bounded rewound queries.
// Record should be called after each authoritative simulation step. Queries never
// mutate the history and exclude the supplied shooter entity.
type LagCompensator struct {
	maxTicks int
	snaps    []lagSnapshot
	peerMax  map[PeerID]int
}

// NewLagCompensator creates a bounded server-side hit history.
func NewLagCompensator(cfg LagCompensationConfig) *LagCompensator {
	maxTicks := cfg.MaxTicks
	if maxTicks <= 0 {
		maxTicks = DefaultLagCompensationTicks
	}
	return &LagCompensator{maxTicks: maxTicks, peerMax: make(map[PeerID]int)}
}

// SetMaxTicks changes the retained history and drops older snapshots immediately.
func (l *LagCompensator) SetMaxTicks(maxTicks int) {
	if maxTicks <= 0 {
		maxTicks = DefaultLagCompensationTicks
	}
	l.maxTicks = maxTicks
	if len(l.snaps) > maxTicks {
		l.snaps = l.snaps[len(l.snaps)-maxTicks:]
	}
}

// MaxTicks returns the configured history bound.
func (l *LagCompensator) MaxTicks() int {
	if l == nil || l.maxTicks <= 0 {
		return DefaultLagCompensationTicks
	}
	return l.maxTicks
}

// SetPeerMaxRewind limits how many ticks peer may claim. A non-positive value
// removes the per-peer limit, leaving the history bound as the effective cap.
func (l *LagCompensator) SetPeerMaxRewind(peer PeerID, ticks int) {
	if l.peerMax == nil {
		l.peerMax = make(map[PeerID]int)
	}
	if ticks <= 0 {
		delete(l.peerMax, peer)
		return
	}
	l.peerMax[peer] = ticks
}

// Record copies the supplied hit volume descriptors for tick. Re-recording
// a tick replaces the existing snapshot. Volumes are sorted by entity ID for
// deterministic query order.
func (l *LagCompensator) Record(tick uint32, two []HitVolume2D, three []HitVolume3D) {
	if l == nil {
		return
	}
	s := lagSnapshot{tick: tick, two: append([]HitVolume2D(nil), two...), three: append([]HitVolume3D(nil), three...)}
	slices.SortFunc(s.two, func(a, b HitVolume2D) int { return cmp.Compare(a.Entity, b.Entity) })
	slices.SortFunc(s.three, func(a, b HitVolume3D) int { return cmp.Compare(a.Entity, b.Entity) })
	for i := range l.snaps {
		if l.snaps[i].tick == tick {
			l.snaps[i] = s
			return
		}
	}
	l.snaps = append(l.snaps, s)
	slices.SortFunc(l.snaps, func(a, b lagSnapshot) int { return cmp.Compare(a.tick, b.tick) })
	if len(l.snaps) > l.MaxTicks() {
		l.snaps = l.snaps[len(l.snaps)-l.MaxTicks():]
	}
}

// Clear drops all recorded server history.
func (l *LagCompensator) Clear() {
	if l != nil {
		l.snaps = nil
	}
}

func (l *LagCompensator) rewind(peer PeerID, requested uint32, alpha float32) (LagRewind, *lagSnapshot, *lagSnapshot) {
	r := LagRewind{RequestedTick: requested, Tick: requested, Alpha: alpha}
	if len(l.snaps) == 0 {
		return r, nil, nil
	}
	if math.IsNaN(float64(alpha)) || alpha < 0 {
		alpha = 0
	}
	if alpha > 1 {
		alpha = 1
	}
	oldest, latest := l.snaps[0].tick, l.snaps[len(l.snaps)-1].tick
	minTick := oldest
	if limit := l.peerMax[peer]; limit > 0 && latest-oldest > uint32(limit) && latest-requested > uint32(limit) {
		minTick = latest - uint32(limit)
	}
	if requested < minTick {
		requested, r.Clamped = minTick, true
	}
	if requested > latest {
		requested, r.Clamped = latest, true
	}
	r.Tick, r.Alpha = requested, alpha
	idx := 0
	for idx+1 < len(l.snaps) && l.snaps[idx+1].tick <= requested {
		idx++
	}
	a, b := &l.snaps[idx], &l.snaps[idx]
	if idx+1 < len(l.snaps) {
		b = &l.snaps[idx+1]
	}
	return r, a, b
}

func lerpShape2D(a, b physics.Shape, alpha float32) physics.Shape {
	if a.Kind != b.Kind {
		return b
	}
	ba, bb := a.Bounds(), b.Bounds()
	ax, ay := ba.Center()
	bx, by := bb.Center()
	return a.Translated((bx-ax)*alpha, (by-ay)*alpha)
}
func lerpShape3D(a, b physics3d.Shape, alpha float32) physics3d.Shape {
	if a.Kind != b.Kind {
		return b
	}
	ba, bb := a.Bounds(), b.Bounds()
	d := bb.Center.Sub(ba.Center).Scale(alpha)
	return a.Translated(d)
}

// Raycast2D queries hit volumes at a client's rendered tick. The returned slice
// is newly allocated. Use Raycast2DInto in a hot path to provide reusable storage.
func (l *LagCompensator) Raycast2D(peer PeerID, tick uint32, alpha float32, shooter EntityID, from, to core.Point) (LagRewind, []LagHit2D) {
	return l.Raycast2DInto(nil, peer, tick, alpha, shooter, from, to)
}

// Raycast2DInto appends rewound hits to dst. Reusing dst keeps the query allocation-free
// for primitive physics shapes.
func (l *LagCompensator) Raycast2DInto(dst []LagHit2D, peer PeerID, tick uint32, alpha float32, shooter EntityID, from, to core.Point) (LagRewind, []LagHit2D) {
	r, a, b := l.rewind(peer, tick, alpha)
	if a == nil {
		return r, dst
	}
	hits := dst
	for _, v := range a.two {
		if v.Entity == shooter {
			continue
		}
		shape := v.Shape
		for _, w := range b.two {
			if w.Entity == v.Entity {
				shape = lerpShape2D(v.Shape, w.Shape, r.Alpha)
				break
			}
		}
		if h, ok := physics.RaycastShape(from, to, shape); ok {
			hits = append(hits, LagHit2D{Entity: v.Entity, Hit: h})
		}
	}
	slices.SortFunc(hits[len(dst):], func(a, b LagHit2D) int {
		if c := cmp.Compare(a.Hit.T, b.Hit.T); c != 0 {
			return c
		}
		return cmp.Compare(a.Entity, b.Entity)
	})
	return r, hits
}

// Overlap2D queries hit volumes at a client's rendered tick.
func (l *LagCompensator) Overlap2D(peer PeerID, tick uint32, alpha float32, shooter EntityID, query physics.Shape) (LagRewind, []LagOverlap2D) {
	r, a, b := l.rewind(peer, tick, alpha)
	if a == nil {
		return r, nil
	}
	var hits []LagOverlap2D
	for _, v := range a.two {
		if v.Entity == shooter {
			continue
		}
		shape := v.Shape
		for _, w := range b.two {
			if w.Entity == v.Entity {
				shape = lerpShape2D(v.Shape, w.Shape, r.Alpha)
				break
			}
		}
		if c := physics.TestShapes(query, shape); c.Hit {
			hits = append(hits, LagOverlap2D{Entity: v.Entity, Contact: c})
		}
	}
	return r, hits
}

// Raycast3D queries hit volumes at a client's rendered tick. The returned slice
// is newly allocated. Use Raycast3DInto in a hot path to provide reusable storage.
func (l *LagCompensator) Raycast3D(peer PeerID, tick uint32, alpha float32, shooter EntityID, ray physics3d.Ray) (LagRewind, []LagHit3D) {
	return l.Raycast3DInto(nil, peer, tick, alpha, shooter, ray)
}

// Raycast3DInto appends rewound hits to dst. Reusing dst keeps the query allocation-free
// for primitive physics shapes.
func (l *LagCompensator) Raycast3DInto(dst []LagHit3D, peer PeerID, tick uint32, alpha float32, shooter EntityID, ray physics3d.Ray) (LagRewind, []LagHit3D) {
	r, a, b := l.rewind(peer, tick, alpha)
	if a == nil {
		return r, dst
	}
	hits := dst
	for _, v := range a.three {
		if v.Entity == shooter {
			continue
		}
		shape := v.Shape
		for _, w := range b.three {
			if w.Entity == v.Entity {
				shape = lerpShape3D(v.Shape, w.Shape, r.Alpha)
				break
			}
		}
		if h, ok := physics3d.RaycastShape(ray, shape); ok {
			hits = append(hits, LagHit3D{Entity: v.Entity, Hit: h})
		}
	}
	slices.SortFunc(hits[len(dst):], func(a, b LagHit3D) int {
		if c := cmp.Compare(a.Hit.T, b.Hit.T); c != 0 {
			return c
		}
		return cmp.Compare(a.Entity, b.Entity)
	})
	return r, hits
}

// Overlap3D queries hit volumes at a client's rendered tick.
func (l *LagCompensator) Overlap3D(peer PeerID, tick uint32, alpha float32, shooter EntityID, query physics3d.Shape) (LagRewind, []LagOverlap3D) {
	r, a, b := l.rewind(peer, tick, alpha)
	if a == nil {
		return r, nil
	}
	var hits []LagOverlap3D
	for _, v := range a.three {
		if v.Entity == shooter {
			continue
		}
		shape := v.Shape
		for _, w := range b.three {
			if w.Entity == v.Entity {
				shape = lerpShape3D(v.Shape, w.Shape, r.Alpha)
				break
			}
		}
		if c := physics3d.TestShapes(query, shape); c.Hit {
			hits = append(hits, LagOverlap3D{Entity: v.Entity, Contact: c})
		}
	}
	return r, hits
}
