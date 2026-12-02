package entities

import (
	"slices"
	"time"
)

// LODSystemOptions configures an LODSystem.
type LODSystemOptions struct {
	// Bands maps distance to a level with the same semantics as ResolveLOD. Bands may be given in any order.
	Bands []LODBand
	// Hysteresis is the boundary margin as a fraction of a level's outer boundary, as ResolveLOD defines it.
	Hysteresis float32
	// Caps limits how many entities may hold a level: Caps[level] > 0 allows at most that many entities at that level, and zero, negative and levels past the slice are uncapped. Caps apply after distance: the farthest entities beyond a cap drop one level, and equal distances demote the larger Entity handle first, so the result never depends on store order.
	Caps []int
	// Cadence maps a level to the number of fixed steps between LODSystem.Simulate updates of an entity at that level: a value <= 1, a negative level and a level past the slice update every step.
	Cadence []int
	// Position returns the 2D world position of e; it must not structurally change the World. When nil, the entity's Transform2D position is used and entities without one are skipped.
	Position func(w *World, e Entity) (x, y float32, ok bool)
}

// LODSystem resolves the simulation level of every entity carrying an LOD component from its distance to the nearest viewer, applies optional per-level caps, and runs per-entity updates on the cadence their level selects.
//
// Callers step LODSystem.Update before the systems that call LODSystem.Simulate in the same step, so a level change decided this step is due this step.
type LODSystem struct {
	bands      []LODBand
	hysteresis float32
	caps       []int
	cadence    []int
	position   func(w *World, e Entity) (x, y float32, ok bool)
	candidates []lodCandidate
	counts     []int
}

// lodCandidate is one entity's resolved distance and level while Update applies caps.
type lodCandidate struct {
	entity   Entity
	distance float32
	level    int
}

// NewLODSystem returns an LODSystem configured with opts. The option slices are copied, so later changes to them do not affect the system.
func NewLODSystem(opts LODSystemOptions) *LODSystem {
	return &LODSystem{
		bands:      slices.Clone(opts.Bands),
		hysteresis: opts.Hysteresis,
		caps:       slices.Clone(opts.Caps),
		cadence:    slices.Clone(opts.Cadence),
		position:   opts.Position,
	}
}

// Update recomputes every entity's LOD level from the nearest viewer, its ResolveLOD hysteresis rules and then the configured caps.
//
// It visits only entities carrying an LOD component, so games opt entities in at spawn. The viewer list is read once per call. It performs no heap allocations once its candidate buffer has grown to the largest number of capped entities, and never mutates component storage structurally.
func (s *LODSystem) Update(w *World, viewers []Viewer) {
	if s == nil || w == nil {
		return
	}
	// Resolve the stores once instead of doing a world map lookup per entity.
	posStore := existingStore[Transform2D](w)
	if s.position != nil {
		posStore = nil
	}
	if len(s.caps) == 0 {
		Each1(w, func(e Entity, lod *LOD) bool {
			x, y, ok := s.coordinates(w, e, posStore)
			if !ok {
				return true
			}
			s.applyDistance(lod, NearestViewerDistance(x, y, viewers))
			return true
		})
		return
	}
	lodStore := existingStore[LOD](w)
	s.candidates = s.candidates[:0]
	Each1(w, func(e Entity, lod *LOD) bool {
		x, y, ok := s.coordinates(w, e, posStore)
		if !ok {
			return true
		}
		distance := NearestViewerDistance(x, y, viewers)
		level := ResolveLOD(lod.Level, distance, s.bands, s.hysteresis)
		lod.LastDistance = distance
		s.candidates = append(s.candidates, lodCandidate{entity: e, distance: distance, level: level})
		return true
	})
	s.applyCaps()
	for i := range s.candidates {
		lod, ok := lodStore.Get(s.candidates[i].entity)
		if !ok {
			// A Position callback that destroyed the entity removed its LOD component too.
			continue
		}
		s.applyLevel(lod, s.candidates[i].level)
	}
}

// Simulate advances every entity carrying LOD to the cadence of its current level and calls fn once for each entity that is due, with the dt accumulated since that entity's last update, including the current step. It returns how many entities were updated.
//
// Step counting and the accumulated dt live in the LOD component, so a level change never loses or doubles time: the next update at the new level receives everything accumulated so far, and an entity entering a faster cadence is due immediately. The state survives a WorldSnapshot when LOD is registered with RegisterCodec, so a reloaded world continues on the same schedule. fn must not add LOD components structurally; use World.Commands for structural changes.
func (s *LODSystem) Simulate(w *World, dt time.Duration, fn LODUpdate) int {
	if s == nil || w == nil || fn == nil {
		return 0
	}
	visited := 0
	Each1(w, func(e Entity, lod *LOD) bool {
		interval := s.interval(lod.Level)
		if lod.Steps+1 < interval {
			lod.Steps++
			lod.Pending += dt
			return true
		}
		elapsed := lod.Pending + dt
		lod.Pending = 0
		lod.Steps = 0
		visited++
		fn(w, e, lod, elapsed)
		return true
	})
	return visited
}

// LODUpdate receives one due entity's LOD state and the dt accumulated since its previous update.
type LODUpdate func(w *World, e Entity, lod *LOD, dt time.Duration)

// applyDistance resolves and applies a distance-based level without caps.
func (s *LODSystem) applyDistance(lod *LOD, distance float32) {
	level := ResolveLOD(lod.Level, distance, s.bands, s.hysteresis)
	s.applyLevel(lod, level)
	lod.LastDistance = distance
}

// applyLevel writes a resolved level, recording the previous level and making an entity that changed level due in the next Simulate.
func (s *LODSystem) applyLevel(lod *LOD, level int) {
	if level == lod.Level {
		return
	}
	lod.Previous = lod.Level
	lod.Level = level
	lod.Steps = s.interval(level) - 1
}

// interval returns the number of steps between Simulate updates at level; missing and non-positive cadences run every step.
func (s *LODSystem) interval(level int) int {
	if level < 0 || level >= len(s.cadence) || s.cadence[level] <= 1 {
		return 1
	}
	return s.cadence[level]
}

// coordinates returns the position LODSystem.Update measures distance from.
func (s *LODSystem) coordinates(w *World, e Entity, posStore *Store[Transform2D]) (float32, float32, bool) {
	if s.position != nil {
		return s.position(w, e)
	}
	if posStore == nil {
		return 0, 0, false
	}
	t, ok := posStore.Get(e)
	if !ok {
		return 0, 0, false
	}
	return t.X, t.Y, true
}

// applyCaps demotes the farthest entities over each positive cap one level, processing levels from nearest to farthest so a demotion can push an entity into a cap that has not been processed yet.
func (s *LODSystem) applyCaps() {
	if len(s.candidates) == 0 {
		return
	}
	minimum, maximum := 0, len(s.caps)-1
	for _, b := range s.bands {
		if b.Level < minimum {
			minimum = b.Level
		}
		if b.Level > maximum {
			maximum = b.Level
		}
	}
	for i := range s.candidates {
		if s.candidates[i].level < minimum {
			minimum = s.candidates[i].level
		}
		if s.candidates[i].level > maximum {
			maximum = s.candidates[i].level
		}
	}
	// Count first: when every capped level is under its limit the sort can be skipped, which is the common case for a crowd smaller than the caps.
	span := maximum - minimum + 1
	if span <= 0 {
		return
	}
	if cap(s.counts) < span {
		s.counts = make([]int, span)
	} else {
		s.counts = s.counts[:span]
		clear(s.counts)
	}
	over := false
	for i := range s.candidates {
		level := s.candidates[i].level
		if level < 0 || level >= len(s.caps) || s.caps[level] <= 0 {
			continue
		}
		s.counts[level-minimum]++
		if s.counts[level-minimum] > s.caps[level] {
			over = true
		}
	}
	if !over {
		return
	}
	// One global farthest-first order serves every level: scanning it for a level yields that level's farthest entities first.
	slices.SortFunc(s.candidates, compareLODFarthest)
	for level := minimum; level <= maximum; level++ {
		if level < 0 || level >= len(s.caps) || s.caps[level] <= 0 {
			continue
		}
		count := 0
		for i := range s.candidates {
			if s.candidates[i].level == level {
				count++
			}
		}
		excess := count - s.caps[level]
		if excess <= 0 {
			continue
		}
		for i := range s.candidates {
			if s.candidates[i].level != level || excess == 0 {
				continue
			}
			s.candidates[i].level = level + 1
			excess--
		}
	}
}

// compareLODFarthest orders candidates farthest distance first, then larger Entity first, a total order independent of store contents.
func compareLODFarthest(a, b lodCandidate) int {
	if a.distance != b.distance {
		if a.distance > b.distance {
			return -1
		}
		return 1
	}
	if a.entity != b.entity {
		if a.entity > b.entity {
			return -1
		}
		return 1
	}
	return 0
}
