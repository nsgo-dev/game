package sceneformat

import (
	"fmt"
	"math"
	"slices"
	"sort"
)

// PartitionPlane selects the 2D coordinate plane used for spatial partitioning:
// "xy" (default, 2D scenes) or "xz" (3D scenes, matching world3d.ChunkStreamer).
const (
	PartitionPlaneXY = "xy"
	PartitionPlaneXZ = "xz"
)

// PartitionGrid describes an extra spatial grid level in a Partition, such as a
// coarse "far" grid for landmarks or large bridges with a larger cell size and
// streaming radius.
type PartitionGrid struct {
	// Name uniquely identifies this extra grid within the partition (for example "far"). Cannot be empty or "default".
	Name string `yaml:"name" schema:"required,minLength=1"`
	// CellSize is the width and height of each square cell in world units; must be a positive finite number.
	CellSize float64 `yaml:"cellSize" schema:"required,exclusiveMinimum=0"`
	// LoadRadius is the Chebyshev cell radius around each streaming source to load; must be positive.
	LoadRadius int `yaml:"loadRadius" schema:"required,minimum=1"`
	// UnloadRadius is the Chebyshev cell radius beyond which cells unload; must be at least LoadRadius.
	UnloadRadius int `yaml:"unloadRadius" schema:"required,minimum=1"`
	// MaxObjectsPerCell optionally caps the recommended number of objects per cell in this grid; 0 falls back to Partition.MaxObjectsPerCell.
	MaxObjectsPerCell int `yaml:"maxObjectsPerCell,omitempty" schema:"minimum=0"`
}

// Partition describes the deterministic grid used to stream a large scene: square cells of CellSize world units, loaded within LoadRadius cells of a streaming source and kept until a source is more than UnloadRadius cells away.
type Partition struct {
	// CellSize is the width and height of each square default-grid cell in world units; must be a positive finite number.
	CellSize float64 `yaml:"cellSize" schema:"required,exclusiveMinimum=0"`
	// LoadRadius is the Chebyshev cell radius around a streaming source to load; must be positive.
	LoadRadius int `yaml:"loadRadius" schema:"required,minimum=1"`
	// UnloadRadius is the Chebyshev cell radius beyond which loaded cells unload; must be at least LoadRadius.
	UnloadRadius int `yaml:"unloadRadius" schema:"required,minimum=1"`
	// Plane optionally selects the partitioning plane: "xy" (default for 2D scenes) or "xz" (3D ground plane).
	Plane string `yaml:"plane,omitempty" schema:"enum=xy|xz"`
	// Grids optionally defines extra named grid levels (for example a coarse "far" grid for landmarks). Objects whose bounds exceed a grid's CellSize automatically promote to the finest coarser grid that fits them, or stay alwaysLoaded.
	Grids []PartitionGrid `yaml:"grids,omitempty"`
	// MaxObjectsPerCell optionally sets the per-cell object budget reported by `game check`; 0 disables the budget check.
	MaxObjectsPerCell int `yaml:"maxObjectsPerCell,omitempty" schema:"minimum=0"`
}

// CellCoord is the integer coordinate of a partition cell; cell (0, 0) covers [0, CellSize) on both axes.
type CellCoord struct{ X, Y int }

// CellKey uniquely identifies a cell across all grids of a partitioned scene.
// Grid is "" for the primary (default) grid, or the PartitionGrid.Name for an extra grid.
type CellKey struct {
	Grid  string
	Coord CellCoord
}

// StreamingSource is a position cells stream around, such as the player or a teleport destination. RadiusScale multiplies the partition's radii; zero or less means 1. Higher Priority loads first; Wait marks a source (such as the player) whose cell loading state is reported by Streamer.Waiting.
type StreamingSource struct {
	X, Y        float64
	Z           float64
	RadiusScale float64
	Priority    int
	Wait        bool
}

// CellObject is the bounds of an object to assign to cells: a rectangle of Width by Height centered on (X, Y). An AlwaysLoaded object belongs to no cell and stays loaded whatever the sources.
type CellObject struct {
	ID            string
	X, Y          float64
	Width, Height float64
	AlwaysLoaded  bool
}

// EffectivePlane returns Plane, defaulting to PartitionPlaneXY ("xy") when empty.
func (p Partition) EffectivePlane() string {
	if p.Plane == PartitionPlaneXZ {
		return PartitionPlaneXZ
	}
	return PartitionPlaneXY
}

// Clone returns a deep copy of p, or nil when p is nil.
func (p *Partition) Clone() *Partition {
	if p == nil {
		return nil
	}
	out := *p
	out.Grids = slices.Clone(p.Grids)
	return &out
}

// Grid returns the grid definition for name ("" returns the primary default grid).
func (p Partition) Grid(name string) (PartitionGrid, bool) {
	if name == "" {
		return PartitionGrid{
			Name:              "",
			CellSize:          p.CellSize,
			LoadRadius:        p.LoadRadius,
			UnloadRadius:      p.UnloadRadius,
			MaxObjectsPerCell: p.MaxObjectsPerCell,
		}, true
	}
	for _, g := range p.Grids {
		if g.Name == name {
			if g.MaxObjectsPerCell == 0 {
				g.MaxObjectsPerCell = p.MaxObjectsPerCell
			}
			return g, true
		}
	}
	return PartitionGrid{}, false
}

// AllGrids returns the primary grid (Name == "") followed by all extra grids, sorted by ascending CellSize (ties break with "" first, then ascending Name).
func (p Partition) AllGrids() []PartitionGrid {
	grids := make([]PartitionGrid, 0, 1+len(p.Grids))
	grids = append(grids, PartitionGrid{
		Name:              "",
		CellSize:          p.CellSize,
		LoadRadius:        p.LoadRadius,
		UnloadRadius:      p.UnloadRadius,
		MaxObjectsPerCell: p.MaxObjectsPerCell,
	})
	for _, g := range p.Grids {
		if g.MaxObjectsPerCell == 0 {
			g.MaxObjectsPerCell = p.MaxObjectsPerCell
		}
		grids = append(grids, g)
	}
	slices.SortFunc(grids, func(a, b PartitionGrid) int {
		if a.CellSize < b.CellSize {
			return -1
		}
		if a.CellSize > b.CellSize {
			return 1
		}
		if a.Name < b.Name {
			return -1
		}
		if a.Name > b.Name {
			return 1
		}
		return 0
	})
	return grids
}

// Partition returns a single-grid Partition representing g.
func (g PartitionGrid) Partition(plane string) Partition {
	return Partition{
		CellSize:          g.CellSize,
		LoadRadius:        g.LoadRadius,
		UnloadRadius:      g.UnloadRadius,
		Plane:             plane,
		MaxObjectsPerCell: g.MaxObjectsPerCell,
	}
}

// Validate reports whether the cell size is a positive finite number, the radii satisfy 0 < LoadRadius <= UnloadRadius (so a source on a cell boundary does not load and unload the same cell every frame), Plane is empty/"xy"/"xz", MaxObjectsPerCell is non-negative, and every extra grid in Grids is valid with a unique non-empty name.
func (p Partition) Validate() error {
	if !(p.CellSize > 0) || math.IsInf(p.CellSize, 0) {
		return fmt.Errorf("sceneformat: partition cellSize must be a positive finite number, got %v", p.CellSize)
	}
	if p.LoadRadius <= 0 {
		return fmt.Errorf("sceneformat: partition loadRadius must be positive, got %d", p.LoadRadius)
	}
	if p.UnloadRadius < p.LoadRadius {
		return fmt.Errorf("sceneformat: partition unloadRadius %d is smaller than loadRadius %d", p.UnloadRadius, p.LoadRadius)
	}
	if p.Plane != "" && p.Plane != PartitionPlaneXY && p.Plane != PartitionPlaneXZ {
		return fmt.Errorf("sceneformat: partition plane %q must be %q or %q", p.Plane, PartitionPlaneXY, PartitionPlaneXZ)
	}
	if p.MaxObjectsPerCell < 0 {
		return fmt.Errorf("sceneformat: partition maxObjectsPerCell must not be negative, got %d", p.MaxObjectsPerCell)
	}
	seen := make(map[string]struct{}, len(p.Grids))
	for i, g := range p.Grids {
		if g.Name == "" {
			return fmt.Errorf("sceneformat: partition grid %d has an empty name", i)
		}
		if g.Name == "default" {
			return fmt.Errorf("sceneformat: partition grid name %q is reserved for the primary grid", g.Name)
		}
		if !validPartitionGridName(g.Name) {
			return fmt.Errorf("sceneformat: partition grid name %q must be a single path-safe segment without separators or whitespace", g.Name)
		}
		if _, dup := seen[g.Name]; dup {
			return fmt.Errorf("sceneformat: duplicate partition grid name %q", g.Name)
		}
		seen[g.Name] = struct{}{}
		if !(g.CellSize > 0) || math.IsInf(g.CellSize, 0) {
			return fmt.Errorf("sceneformat: partition grid %q cellSize must be a positive finite number, got %v", g.Name, g.CellSize)
		}
		if g.LoadRadius <= 0 {
			return fmt.Errorf("sceneformat: partition grid %q loadRadius must be positive, got %d", g.Name, g.LoadRadius)
		}
		if g.UnloadRadius < g.LoadRadius {
			return fmt.Errorf("sceneformat: partition grid %q unloadRadius %d is smaller than loadRadius %d", g.Name, g.UnloadRadius, g.LoadRadius)
		}
		if g.MaxObjectsPerCell < 0 {
			return fmt.Errorf("sceneformat: partition grid %q maxObjectsPerCell must not be negative, got %d", g.Name, g.MaxObjectsPerCell)
		}
	}
	return nil
}

// Coord returns the cell containing the point (x, y).
func (p Partition) Coord(x, y float64) CellCoord {
	return CellCoord{int(math.Floor(x / p.CellSize)), int(math.Floor(y / p.CellSize))}
}

// Cells assigns an object to every cell its bounds touch, in row-major order (Y, then X), so an object larger than one cell is never attached only by its origin. A bounds edge lying exactly on a cell boundary does not touch the next cell; a zero-size object belongs to the cell containing its position. It returns nil for an AlwaysLoaded object, for an invalid partition, and for non-finite or negative bounds.
func (p Partition) Cells(o CellObject) []CellCoord {
	if o.AlwaysLoaded || p.Validate() != nil || !finite(o.X, o.Y, o.Width, o.Height) || o.Width < 0 || o.Height < 0 {
		return nil
	}
	x0, y0 := o.X-o.Width/2, o.Y-o.Height/2
	x1, y1 := o.X+o.Width/2, o.Y+o.Height/2
	lo, hi := p.Coord(x0, y0), p.Coord(math.Nextafter(x1, math.Inf(-1)), math.Nextafter(y1, math.Inf(-1)))
	hi.X, hi.Y = max(hi.X, lo.X), max(hi.Y, lo.Y)
	out := make([]CellCoord, 0, (hi.X-lo.X+1)*(hi.Y-lo.Y+1))
	for y := lo.Y; y <= hi.Y; y++ {
		for x := lo.X; x <= hi.X; x++ {
			out = append(out, CellCoord{x, y})
		}
	}
	return out
}

// Needed returns the cells within LoadRadius cells (scaled per source) of any source, in row-major order (Y, then X). Sources with a non-finite position are skipped, and an invalid partition returns nil.
func (p Partition) Needed(sources []StreamingSource) []CellCoord {
	return p.around(sources, p.LoadRadius)
}

// Retained returns the cells within UnloadRadius cells (scaled per source) of any source, in the same order as Needed. A loaded cell missing from Retained can be unloaded; because UnloadRadius is at least LoadRadius, every cell in Needed is also in Retained.
func (p Partition) Retained(sources []StreamingSource) []CellCoord {
	return p.around(sources, p.UnloadRadius)
}

// sourceCoords returns the 2D partitioning coordinates for s under plane ("xy" or "xz").
func (s StreamingSource) planeCoords(plane string) (float64, float64) {
	if plane == PartitionPlaneXZ {
		return s.X, s.Z
	}
	return s.X, s.Y
}

// NeededOrdered returns the cells within LoadRadius of any source in deterministic streaming load order: highest source Priority first, then shortest Euclidean distance from cell center to nearest covering source (breaking exact boundary ties in favor of the source's own cell), then cell coordinate (Y, then X).
func (p Partition) NeededOrdered(sources []StreamingSource) []CellCoord {
	cells := p.Needed(sources)
	if len(cells) <= 1 {
		return cells
	}
	plane := p.EffectivePlane()
	type srcInfo struct {
		x, y     float64
		center   CellCoord
		loadR    int
		priority int
	}
	valid := make([]srcInfo, 0, len(sources))
	for _, s := range sources {
		sx, sy := s.planeCoords(plane)
		if !finite(sx, sy) {
			continue
		}
		scale := s.RadiusScale
		if !(scale > 0) || math.IsInf(scale, 0) {
			scale = 1
		}
		valid = append(valid, srcInfo{
			x:        sx,
			y:        sy,
			center:   p.Coord(sx, sy),
			loadR:    int(math.Ceil(float64(p.LoadRadius) * scale)),
			priority: s.Priority,
		})
	}
	type rank struct {
		priority int
		ownCell  bool
		distSq   float64
	}
	rankOf := func(c CellCoord) rank {
		cx := (float64(c.X) + 0.5) * p.CellSize
		cy := (float64(c.Y) + 0.5) * p.CellSize
		best := rank{priority: math.MinInt, distSq: math.Inf(1)}
		for _, s := range valid {
			dx := c.X - s.center.X
			if dx < 0 {
				dx = -dx
			}
			dy := c.Y - s.center.Y
			if dy < 0 {
				dy = -dy
			}
			if max(dx, dy) > s.loadR {
				continue
			}
			d2 := (cx-s.x)*(cx-s.x) + (cy-s.y)*(cy-s.y)
			cand := rank{priority: s.priority, ownCell: c == s.center, distSq: d2}
			if cand.priority > best.priority ||
				(cand.priority == best.priority && cand.ownCell && !best.ownCell) ||
				(cand.priority == best.priority && cand.ownCell == best.ownCell && cand.distSq < best.distSq) {
				best = cand
			}
		}
		return best
	}
	slices.SortFunc(cells, func(a, b CellCoord) int {
		ra, rb := rankOf(a), rankOf(b)
		if ra.priority != rb.priority {
			if ra.priority > rb.priority {
				return -1
			}
			return 1
		}
		if ra.ownCell != rb.ownCell {
			if ra.ownCell {
				return -1
			}
			return 1
		}
		if ra.distSq < rb.distSq {
			return -1
		}
		if ra.distSq > rb.distSq {
			return 1
		}
		return compareCellCoord(a, b)
	})
	return cells
}

func (p Partition) around(sources []StreamingSource, radius int) []CellCoord {
	if p.Validate() != nil {
		return nil
	}
	plane := p.EffectivePlane()
	set := map[CellCoord]struct{}{}
	for _, s := range sources {
		sx, sy := s.planeCoords(plane)
		if !finite(sx, sy) {
			continue
		}
		scale := s.RadiusScale
		if !(scale > 0) || math.IsInf(scale, 0) {
			scale = 1
		}
		center := p.Coord(sx, sy)
		r := int(math.Ceil(float64(radius) * scale))
		for y := center.Y - r; y <= center.Y+r; y++ {
			for x := center.X - r; x <= center.X+r; x++ {
				set[CellCoord{x, y}] = struct{}{}
			}
		}
	}
	out := make([]CellCoord, 0, len(set))
	for c := range set {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Y != out[j].Y {
			return out[i].Y < out[j].Y
		}
		return out[i].X < out[j].X
	})
	return out
}

func compareCellCoord(a, b CellCoord) int {
	if a.Y != b.Y {
		if a.Y < b.Y {
			return -1
		}
		return 1
	}
	if a.X < b.X {
		return -1
	}
	if a.X > b.X {
		return 1
	}
	return 0
}

func compareCellKey(a, b CellKey) int {
	if a.Grid != b.Grid {
		if a.Grid < b.Grid {
			return -1
		}
		return 1
	}
	return compareCellCoord(a.Coord, b.Coord)
}

func validPartitionGridName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	for _, r := range name {
		if r <= ' ' || r == 0x7f {
			return false
		}
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			return false
		}
	}
	return true
}

func finite(vs ...float64) bool {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}
