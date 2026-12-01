// Package match3 is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package match3 provides deterministic match detection for grid puzzles.
package match3

import "sort"

// Point identifies a cell by its column and row.
type Point struct{ X, Y int }

// Board is a rectangular deterministic match-3 grid. Zero cells are empty.
type Board struct {
	Width, Height int
	Cells         []int
}

// New returns a board with a copy of cells.
func New(width, height int, cells []int) Board {
	b := Board{Width: width, Height: height, Cells: append([]int(nil), cells...)}
	return b
}

// At returns the cell at x,y, or zero outside the board.
func (b Board) At(x, y int) int {
	if x < 0 || y < 0 || x >= b.Width || y >= b.Height {
		return 0
	}
	i := y*b.Width + x
	if i < 0 || i >= len(b.Cells) {
		return 0
	}
	return b.Cells[i]
}

// Matches returns all cells belonging to horizontal or vertical runs of three
// or more equal non-zero pieces, sorted by row then column.
func (b Board) Matches() []Point {
	seen := map[Point]bool{}
	for y := 0; y < b.Height; y++ {
		for x := 0; x < b.Width; {
			v := b.At(x, y)
			start := x
			for x < b.Width && b.At(x, y) == v && v != 0 {
				x++
			}
			if v != 0 && x-start >= 3 {
				for i := start; i < x; i++ {
					seen[Point{i, y}] = true
				}
			}
			if x == start {
				x++
			}
		}
	}
	for x := 0; x < b.Width; x++ {
		for y := 0; y < b.Height; {
			v := b.At(x, y)
			start := y
			for y < b.Height && b.At(x, y) == v && v != 0 {
				y++
			}
			if v != 0 && y-start >= 3 {
				for i := start; i < y; i++ {
					seen[Point{x, i}] = true
				}
			}
			if y == start {
				y++
			}
		}
	}
	out := make([]Point, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Y == out[j].Y {
			return out[i].X < out[j].X
		}
		return out[i].Y < out[j].Y
	})
	return out
}

// Swap exchanges adjacent cells and reports whether the resulting board has a match.
func (b *Board) Swap(a, c Point) bool {
	if b == nil || !b.inBounds(a) || !b.inBounds(c) || abs(a.X-c.X)+abs(a.Y-c.Y) != 1 {
		return false
	}
	if a.X < 0 || a.Y < 0 || a.X >= b.Width || a.Y >= b.Height ||
		c.X < 0 || c.Y < 0 || c.X >= b.Width || c.Y >= b.Height {
		return false
	}
	ai, ci := a.Y*b.Width+a.X, c.Y*b.Width+c.X
	if ai < 0 || ci < 0 || ai >= len(b.Cells) || ci >= len(b.Cells) {
		return false
	}
	b.Cells[ai], b.Cells[ci] = b.Cells[ci], b.Cells[ai]
	if len(b.Matches()) == 0 {
		b.Cells[ai], b.Cells[ci] = b.Cells[ci], b.Cells[ai]
		return false
	}
	return true
}

func (b Board) inBounds(p Point) bool {
	return p.X >= 0 && p.Y >= 0 && p.X < b.Width && p.Y < b.Height
}
func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
