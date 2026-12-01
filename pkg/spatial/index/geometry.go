// Package index is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package index provides a headless, float64 spatial index.
// It has no dependency on NSGo's UI runtime, so simulations and servers can use
// it directly.
package index

import "math"

// Point is a two-dimensional position in simulation coordinates.
type Point struct{ X, Y float64 }

// Size is a non-negative width and height.
type Size struct{ Width, Height float64 }

// Bounds is an axis-aligned rectangle. Its edges are Origin plus Size.
type Bounds struct {
	Origin Point
	Size   Size
}

// Contains reports whether p is inside the half-open rectangle.
func (b Bounds) Contains(p Point) bool {
	return validNonEmptyBounds(b) && p.X >= b.Origin.X && p.X < b.Origin.X+b.Size.Width && p.Y >= b.Origin.Y && p.Y < b.Origin.Y+b.Size.Height
}

// Intersects reports whether rectangles overlap with positive area.
func Intersects(a, b Bounds) bool {
	if !validNonEmptyBounds(a) || !validNonEmptyBounds(b) {
		return false
	}
	return a.Origin.X < b.Origin.X+b.Size.Width && a.Origin.X+a.Size.Width > b.Origin.X && a.Origin.Y < b.Origin.Y+b.Size.Height && a.Origin.Y+a.Size.Height > b.Origin.Y
}

func isFinitePoint(p Point) bool {
	return !math.IsNaN(p.X) && !math.IsInf(p.X, 0) && !math.IsNaN(p.Y) && !math.IsInf(p.Y, 0)
}
func isFiniteFloat(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func validNonEmptyBounds(b Bounds) bool {
	if !(b.Size.Width > 0 && b.Size.Height > 0) || !isFinitePoint(b.Origin) || !isFiniteFloat(b.Size.Width) || !isFiniteFloat(b.Size.Height) {
		return false
	}
	return isFiniteFloat(b.Origin.X+b.Size.Width) && isFiniteFloat(b.Origin.Y+b.Size.Height)
}
