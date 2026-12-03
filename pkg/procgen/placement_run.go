package procgen

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/game/internal/detmath"
	"github.com/nsgo-dev/game/pkg/random"
)

// poissonAttempts is how many candidates Bridson's algorithm tries around an active point before retiring it, and shapeAttempts how many darts per requested point a shape step throws before giving up on reaching its count.
const (
	poissonAttempts = 30
	shapeAttempts   = 30
)

// placed is a point while the steps run, in float64 so chained steps do not round through float32.
type placed struct {
	x, y, rot, scale float64
	prefab           string
}

// Points runs p's steps over an area of width by height cells and returns the points of the steps that spawn (those with a prefab or a spawn list): the steps' points in step order, and each step's points ordered by Y and then X.
//
// Every step samples from a random.Stream forked from Seed by the step's ID and draws the rest of its randomness from children of that stream forked by purpose (density, noise, transform, spawn), so the same file and area give the same points on every machine, and adding a transform or a spawn list to a step does not move its points. Grid and poisson steps sample the area; shape steps sample their shapes wherever they lie, so their points may fall outside the area. An area with no cells gives no grid or poisson points.
//
// Points follows the steps' arithmetic without fused multiply-add, so a file gives bit-identical points on amd64 and arm64.
//
// p must pass Validate, as every Placement ParsePlacement returns does; Points panics with Validate's error otherwise, since a step such as a poisson sampler without a minDistance would never finish.
func (p *Placement) Points(width, height int) []PlacementPoint {
	if err := p.Validate(); err != nil {
		panic(err)
	}
	var out []PlacementPoint
	sets := make(map[string][]placed, len(p.Steps))
	root := random.New(p.Seed)
	for i := range p.Steps {
		s := &p.Steps[i]
		stream := root.Fork(s.ID)
		var pts []placed
		switch {
		case s.Sampler == SamplerGrid:
			pts = sampleGrid(stream, s, width, height)
		case s.Sampler == SamplerPoisson:
			pts = samplePoisson(stream, s.MinDistance, float64(width), float64(height))
		case s.Sampler == SamplerShape:
			pts = sampleShapes(stream, s)
		case s.Filter == FilterDensity:
			pts = filterDensity(stream, s, sets[s.Input])
		case s.Filter == FilterDistanceTo:
			pts = filterDistanceTo(s, sets[s.Input], sets[s.To])
		case s.Filter == FilterSubtract:
			pts = slices.DeleteFunc(slices.Clone(sets[s.Input]), func(pt placed) bool { return insideAny(s.Shapes, pt.x, pt.y) })
		default:
			continue
		}
		pts = transform(stream.Fork("transform"), s, pts)
		if s.spawns() {
			assignPrefabs(stream.Fork("spawn"), s, pts)
			for j, pt := range pts {
				out = append(out, PlacementPoint{X: float32(pt.x), Y: float32(pt.y), Rotation: float32(pt.rot), Scale: float32(pt.scale), ID: fmt.Sprintf("%s-%d", s.ID, j), Step: s.ID, Prefab: pt.prefab})
			}
		}
		sets[s.ID] = pts
	}
	return out
}

func newPlaced(x, y float64) placed { return placed{x: x, y: y, scale: 1} }

func sortPlaced(pts []placed) {
	slices.SortStableFunc(pts, func(a, b placed) int {
		if c := cmp.Compare(a.y, b.y); c != 0 {
			return c
		}
		return cmp.Compare(a.x, b.x)
	})
}

// sampleGrid places a point at every cell whose coordinates are multiples of the step's spacing, then keeps Count of them chosen with the step's own stream; this order of draws is what the grid sampler has always used, so existing files keep their points.
func sampleGrid(stream *random.Stream, s *PlacementStep, width, height int) []placed {
	if width <= 0 || height <= 0 {
		return nil
	}
	spacing := max(s.Spacing, 1)
	var cells [][2]int
	for y := 0; y < height; y += spacing {
		for x := 0; x < width; x += spacing {
			cells = append(cells, [2]int{x, y})
		}
	}
	if s.Count > 0 && s.Count < len(cells) {
		random.Shuffle(stream, cells)
		cells = cells[:s.Count]
	}
	pts := make([]placed, len(cells))
	for i, c := range cells {
		pts[i] = newPlaced(float64(c[0]), float64(c[1]))
	}
	sortPlaced(pts)
	return pts
}

// pointHash buckets points into square cells of side cell, so "is any point within r" looks at a few buckets instead of every point.
type pointHash struct {
	cell    float64
	buckets map[[2]int][]placed
}

func newPointHash(cell float64) *pointHash {
	return &pointHash{cell: cell, buckets: make(map[[2]int][]placed)}
}

func (h *pointHash) key(x, y float64) [2]int {
	return [2]int{int(math.Floor(x / h.cell)), int(math.Floor(y / h.cell))}
}

func (h *pointHash) add(pt placed) {
	k := h.key(pt.x, pt.y)
	h.buckets[k] = append(h.buckets[k], pt)
}

// within reports whether a point lies closer than r to (x, y), or at exactly r when inclusive is set.
func (h *pointHash) within(x, y, r float64, inclusive bool) bool {
	r2 := float64(r * r)
	span := int(math.Ceil(r / h.cell))
	k := h.key(x, y)
	for by := k[1] - span; by <= k[1]+span; by++ {
		for bx := k[0] - span; bx <= k[0]+span; bx++ {
			for _, q := range h.buckets[[2]int{bx, by}] {
				d2 := dist2(q.x, q.y, x, y)
				if d2 < r2 || (inclusive && d2 == r2) {
					return true
				}
			}
		}
	}
	return false
}

func dist2(ax, ay, bx, by float64) float64 {
	dx, dy := ax-bx, ay-by
	return float64(dx*dx) + float64(dy*dy)
}

// samplePoisson fills [0, w) × [0, h) with Bridson's algorithm: no two points closer than d, and no room left for another.
func samplePoisson(stream *random.Stream, d, w, h float64) []placed {
	if w <= 0 || h <= 0 {
		return nil
	}
	grid := newPointHash(d)
	first := newPlaced(stream.Range(0, w), stream.Range(0, h))
	pts := []placed{first}
	grid.add(first)
	active := []int{0}
	for len(active) > 0 {
		ai := stream.Intn(len(active))
		base := pts[active[ai]]
		found := false
		for range poissonAttempts {
			dx, dy := stream.OnCircle()
			r := stream.Range(d, 2*d)
			x := detmath.MulAdd64(dx, r, base.x)
			y := detmath.MulAdd64(dy, r, base.y)
			if x < 0 || x >= w || y < 0 || y >= h || grid.within(x, y, d, false) {
				continue
			}
			pt := newPlaced(x, y)
			grid.add(pt)
			active = append(active, len(pts))
			pts = append(pts, pt)
			found = true
			break
		}
		if !found {
			active[ai] = active[len(active)-1]
			active = active[:len(active)-1]
		}
	}
	sortPlaced(pts)
	return pts
}

// sampleShapes throws darts uniformly over the shapes' bounding box and keeps those inside a shape and, with a minDistance, far enough from the points kept so far, until it has Count points or has thrown shapeAttempts darts per point.
func sampleShapes(stream *random.Stream, s *PlacementStep) []placed {
	minX, minY, maxX, maxY := shapesBounds(s.Shapes)
	var grid *pointHash
	if s.MinDistance > 0 {
		grid = newPointHash(s.MinDistance)
	}
	var pts []placed
	for range s.Count * shapeAttempts {
		if len(pts) == s.Count {
			break
		}
		x, y := stream.InRect(minX, minY, maxX-minX, maxY-minY)
		if !insideAny(s.Shapes, x, y) {
			continue
		}
		pt := newPlaced(x, y)
		if grid != nil {
			if grid.within(x, y, s.MinDistance, false) {
				continue
			}
			grid.add(pt)
		}
		pts = append(pts, pt)
	}
	sortPlaced(pts)
	return pts
}

func shapesBounds(shapes []PlacementShape) (minX, minY, maxX, maxY float64) {
	minX, minY = math.Inf(1), math.Inf(1)
	maxX, maxY = math.Inf(-1), math.Inf(-1)
	grow := func(x0, y0, x1, y1 float64) {
		minX, minY = min(minX, x0), min(minY, y0)
		maxX, maxY = max(maxX, x1), max(maxY, y1)
	}
	for _, sh := range shapes {
		if c := sh.Circle; c != nil {
			grow(c.X-c.Radius, c.Y-c.Radius, c.X+c.Radius, c.Y+c.Radius)
		}
		for _, v := range sh.Polygon {
			grow(v[0], v[1], v[0], v[1])
		}
	}
	return minX, minY, maxX, maxY
}

func insideAny(shapes []PlacementShape, x, y float64) bool {
	for _, sh := range shapes {
		if sh.contains(x, y) {
			return true
		}
	}
	return false
}

// contains reports whether (x, y) is inside the shape: within a circle's radius, edge included, or inside a polygon by the even-odd rule.
func (sh PlacementShape) contains(x, y float64) bool {
	if c := sh.Circle; c != nil {
		return dist2(x, y, c.X, c.Y) <= float64(c.Radius*c.Radius)
	}
	inside := false
	n := len(sh.Polygon)
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		xi, yi := sh.Polygon[i][0], sh.Polygon[i][1]
		xj, yj := sh.Polygon[j][0], sh.Polygon[j][1]
		if (yi > y) == (yj > y) {
			continue
		}
		t := float64((y-yi)*(xj-xi)) / (yj - yi)
		if x < xi+t {
			inside = !inside
		}
	}
	return inside
}

// filterDensity keeps each point with probability Density, times noise mapped to [0, 1] when NoiseFrequency is set. It draws one number per input point, in the input's order.
func filterDensity(stream *random.Stream, s *PlacementStep, in []placed) []placed {
	draws := stream.Fork("density")
	var noise *random.Noise
	if s.NoiseFrequency > 0 {
		noise = random.NewNoise(stream.Fork("noise").Uint64())
	}
	var out []placed
	for _, pt := range in {
		keep := s.Density
		if noise != nil {
			n := noise.Simplex2D(float64(pt.x*s.NoiseFrequency), float64(pt.y*s.NoiseFrequency))
			keep = float64(keep * float64((n+1)*0.5))
		}
		if draws.Float64() < keep {
			out = append(out, pt)
		}
	}
	return out
}

// filterDistanceTo keeps the points of in whose nearest point in to is at least MinDistance away and, with a MaxDistance, at most MaxDistance away. An empty to set keeps every point when only MinDistance is set and none when MaxDistance is set.
func filterDistanceTo(s *PlacementStep, in, to []placed) []placed {
	var near, far *pointHash
	if s.MinDistance > 0 {
		near = newPointHash(s.MinDistance)
	}
	if s.MaxDistance > 0 {
		far = newPointHash(s.MaxDistance)
	}
	for _, q := range to {
		if near != nil {
			near.add(q)
		}
		if far != nil {
			far.add(q)
		}
	}
	var out []placed
	for _, pt := range in {
		if near != nil && near.within(pt.x, pt.y, s.MinDistance, false) {
			continue
		}
		if far != nil && !far.within(pt.x, pt.y, s.MaxDistance, true) {
			continue
		}
		out = append(out, pt)
	}
	return out
}

// transform applies the step's rotation, scale and jitter to a copy of its points, drawing rotation, scale and jitter for each point in turn, and sorts the result again when jitter moved the points.
func transform(stream *random.Stream, s *PlacementStep, in []placed) []placed {
	if len(s.Rotation) == 0 && len(s.Scale) == 0 && s.Jitter == 0 {
		return in
	}
	out := slices.Clone(in)
	for i := range out {
		pt := &out[i]
		if len(s.Rotation) == 2 {
			pt.rot = stream.Range(s.Rotation[0], s.Rotation[1])
		}
		if len(s.Scale) == 2 {
			pt.scale = stream.Range(s.Scale[0], s.Scale[1])
		}
		if s.Jitter > 0 {
			dx, dy := stream.InCircle(s.Jitter)
			// The explicit conversions keep an inlined InCircle product from fusing with the add.
			pt.x += float64(dx)
			pt.y += float64(dy)
		}
	}
	if s.Jitter > 0 {
		sortPlaced(out)
	}
	return out
}

// assignPrefabs sets each point's prefab: the step's Prefab, or one of its Spawn entries drawn by weight for each point in order.
func assignPrefabs(stream *random.Stream, s *PlacementStep, pts []placed) {
	if s.Prefab != "" {
		for i := range pts {
			pts[i].prefab = s.Prefab
		}
		return
	}
	weights := make([]float64, len(s.Spawn))
	for i, e := range s.Spawn {
		weights[i] = e.Weight
		if weights[i] == 0 {
			weights[i] = 1
		}
	}
	for i := range pts {
		pts[i].prefab = s.Spawn[stream.WeightedIndex(weights)].Prefab
	}
}
