package entities

import (
	"math"
	"time"
)

// LOD is the per-entity simulation level-of-detail state a game stores as a component and updates with ResolveLOD or LODSystem.
type LOD struct {
	// Level is the current simulation level; 0 is full rate and higher levels are cheaper.
	Level int
	// Previous is the level the entity held before its last change.
	Previous int
	// Steps counts the fixed steps since the entity's last update at its level.
	Steps int
	// LastDistance is the nearest-viewer distance used for the last level resolution.
	LastDistance float32
	// Pending is the dt accumulated since the entity's last LODSystem.Simulate update. It carries over unchanged when the level changes, so the first update at a new level receives the whole elapsed time exactly once.
	Pending time.Duration
}

// LODBand maps every distance up to and including MaxDistance to Level.
type LODBand struct {
	MaxDistance float32
	Level       int
}

// Viewer is a 2D position, such as a camera or player, that entities measure their LOD distance from.
type Viewer struct{ X, Y float32 }

// ResolveLOD returns the level for an entity at distance from its nearest viewer, given its current level.
//
// The target level is that of the band with the smallest MaxDistance not below distance; beyond every band it is the level of the band with the largest MaxDistance. Bands may be given in any order, and bands with equal MaxDistance resolve to the first one in the slice. hysteresis is a fraction of a boundary's distance that distance must cross beyond the boundary before the level changes, where a level's boundary is the largest MaxDistance among its bands: moving to a farther level requires leaving the current level's boundary*(1+hysteresis), and moving to a nearer level requires coming within the target level's boundary*(1-hysteresis). With no bands, a NaN distance, or a non-positive hysteresis the corresponding rule is skipped and current or the plain target is returned. ResolveLOD does not allocate.
func ResolveLOD(current int, distance float32, bands []LODBand, hysteresis float32) int {
	if len(bands) == 0 || math.IsNaN(float64(distance)) {
		return current
	}
	target, found := bandLevel(distance, bands)
	if !found {
		target = farthestBand(bands).Level
	}
	if hysteresis <= 0 || target == current {
		return target
	}
	if target > current {
		if b, ok := bandOf(current, bands); ok && distance <= b.MaxDistance*(1+hysteresis) {
			return current
		}
		return target
	}
	if b, ok := bandOf(target, bands); ok && distance >= b.MaxDistance*(1-hysteresis) {
		return current
	}
	return target
}

// bandLevel returns the level of the nearest band whose MaxDistance is at least distance.
func bandLevel(distance float32, bands []LODBand) (int, bool) {
	best := -1
	for i, b := range bands {
		if distance <= b.MaxDistance && (best < 0 || b.MaxDistance < bands[best].MaxDistance) {
			best = i
		}
	}
	if best < 0 {
		return 0, false
	}
	return bands[best].Level, true
}

// farthestBand returns the first band with the largest MaxDistance.
func farthestBand(bands []LODBand) LODBand {
	best := bands[0]
	for _, b := range bands[1:] {
		if b.MaxDistance > best.MaxDistance {
			best = b
		}
	}
	return best
}

// bandOf returns the farthest band that resolves to level, whose MaxDistance is that level's outer boundary.
func bandOf(level int, bands []LODBand) (LODBand, bool) {
	var best LODBand
	found := false
	for _, b := range bands {
		if b.Level == level && (!found || b.MaxDistance > best.MaxDistance) {
			best, found = b, true
		}
	}
	return best, found
}

// NearestViewerDistance returns the Euclidean distance from (x, y) to the nearest viewer, or math.MaxFloat32 when viewers is empty.
func NearestViewerDistance(x, y float32, viewers []Viewer) float32 {
	best := float32(math.MaxFloat32)
	for _, v := range viewers {
		dx, dy := float64(x-v.X), float64(y-v.Y)
		d := float32(math.Sqrt(dx*dx + dy*dy))
		if d < best {
			best = d
		}
	}
	return best
}
