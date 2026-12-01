// Package placement is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package placement provides deterministic square-grid footprint placement.
package placement

import "fmt"

// Cell identifies a square grid coordinate.
type Cell struct{ X, Y int }

// Footprint lists occupied cells relative to a placement origin.
type Footprint struct {
	ID    string
	Cells []Cell
}

// Grid stores values occupying a bounded square grid.
type Grid[T comparable] struct {
	Width, Height int
	cells         map[Cell]T
}

// Failure explains why one footprint cell cannot be placed.
type Failure struct {
	Cell   Cell
	Reason string
}

// New returns an empty grid with the given dimensions.
func New[T comparable](width, height int) *Grid[T] {
	return &Grid[T]{Width: width, Height: height, cells: make(map[Cell]T)}
}

// CanPlace reports every out-of-bounds or occupied cell for a footprint.
func (g *Grid[T]) CanPlace(f Footprint, at Cell) []Failure {
	if g == nil {
		return []Failure{{Cell: at, Reason: "nil grid"}}
	}
	var out []Failure
	seen := make(map[Cell]struct{}, len(f.Cells))
	if len(f.Cells) == 0 {
		return []Failure{{Cell: at, Reason: "empty footprint"}}
	}
	for _, rel := range f.Cells {
		c := Cell{at.X + rel.X, at.Y + rel.Y}
		if _, duplicate := seen[c]; duplicate {
			out = append(out, Failure{c, "duplicate footprint cell"})
		} else if c.X < 0 || c.Y < 0 || c.X >= g.Width || c.Y >= g.Height {
			out = append(out, Failure{c, "outside grid"})
		} else if _, ok := g.cells[c]; ok {
			out = append(out, Failure{c, "occupied"})
		}
		seen[c] = struct{}{}
	}
	return out
}

// Place stores value in every cell of a footprint, or returns its first failure.
func (g *Grid[T]) Place(f Footprint, at Cell, value T) error {
	if bad := g.CanPlace(f, at); len(bad) > 0 {
		return fmt.Errorf("placement: cannot place %q at (%d,%d): %s", f.ID, at.X, at.Y, bad[0].Reason)
	}
	for _, r := range f.Cells {
		g.cells[Cell{at.X + r.X, at.Y + r.Y}] = value
	}
	return nil
}

// Remove clears every cell occupied by a footprint.
func (g *Grid[T]) Remove(f Footprint, at Cell) {
	if g == nil {
		return
	}
	for _, r := range f.Cells {
		delete(g.cells, Cell{at.X + r.X, at.Y + r.Y})
	}
}

// At returns the value occupying c.
func (g *Grid[T]) At(c Cell) (T, bool) {
	if g == nil {
		var zero T
		return zero, false
	}
	v, ok := g.cells[c]
	return v, ok
}

// Rotate rotates a footprint clockwise in 90-degree increments around its origin.
func Rotate(f Footprint, quarterTurns int) Footprint {
	n := ((quarterTurns % 4) + 4) % 4
	out := Footprint{ID: f.ID, Cells: append([]Cell(nil), f.Cells...)}
	for range n {
		for i, c := range out.Cells {
			out.Cells[i] = Cell{-c.Y, c.X}
		}
	}
	return out
}
