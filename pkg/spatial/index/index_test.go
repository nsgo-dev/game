package index

import (
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
)

type rectItem struct {
	id     int
	bounds Bounds
}

func makeBounds(x, y, w, h float64) Bounds {
	return Bounds{Origin: Point{X: x, Y: y}, Size: Size{Width: w, Height: h}}
}

func bruteQuery(items []rectItem, area Bounds) []int {
	var out []int
	for _, it := range items {
		if Intersects(it.bounds, area) {
			out = append(out, it.id)
		}
	}
	slices.Sort(out)
	return out
}

func bruteQueryPoint(items []rectItem, p Point) []int {
	var out []int
	for _, it := range items {
		if it.bounds.Contains(p) {
			out = append(out, it.id)
		}
	}
	slices.Sort(out)
	return out
}

func bruteQueryCircle(items []rectItem, center Point, radius float64) []int {
	if !isFinitePoint(center) || !isFiniteFloat(radius) || radius < 0 {
		return nil
	}
	r2 := radius * radius
	var out []int
	for _, it := range items {
		if validNonEmptyBounds(it.bounds) && circleIntersectsBounds(center, r2, it.bounds) {
			out = append(out, it.id)
		}
	}
	slices.Sort(out)
	return out
}

func TestHashAndQuadtreeEquivalence1000(t *testing.T) {
	rng := rand.New(rand.NewPCG(224, 99991))
	world := makeBounds(-500, -500, 1000, 1000)

	items := make([]rectItem, 0, 1200)
	special := []Bounds{
		makeBounds(-500, -500, 32, 32),   // world top-left corner
		makeBounds(468, 468, 32, 32),     // world bottom-right corner
		makeBounds(-16, -16, 32, 32),     // straddling origin
		makeBounds(-600, -600, 150, 150), // partially outside world
		makeBounds(700, 700, 80, 80),     // fully outside world
		makeBounds(-400, -20, 800, 40),   // spans many cells horizontally
		makeBounds(64, 64, 64, 64),       // exact cell-aligned
		makeBounds(128, 64, 64, 64),      // touching right edge of previous
		makeBounds(0, 0, 0, 10),          // degenerate empty width
		makeBounds(0, 0, 10, 0),          // degenerate empty height
	}
	for _, b := range special {
		items = append(items, rectItem{id: len(items), bounds: b})
	}
	for len(items) < 1200 {
		x := rng.Float64()*1100 - 550
		y := rng.Float64()*1100 - 550
		w := 1 + rng.Float64()*80
		h := 1 + rng.Float64()*80
		items = append(items, rectItem{id: len(items), bounds: makeBounds(x, y, w, h)})
	}

	sh := NewHash[int](64)
	qt := NewQuadtree[int](world, 8, 8)
	for _, it := range items {
		sh.Insert(it.id, it.bounds)
		qt.Insert(it.id, it.bounds)
	}
	if sh.Len() != len(items) || qt.Len() != len(items) {
		t.Fatalf("Len mismatch: sh=%d qt=%d want=%d", sh.Len(), qt.Len(), len(items))
	}

	queries := []Bounds{
		makeBounds(0, 0, 0, 0),
		makeBounds(-650, -650, 200, 200),
		makeBounds(650, 650, 200, 200),
		makeBounds(64, 64, 64, 64),
		makeBounds(-1000, -1000, 2000, 2000),
	}
	for range 100 {
		queries = append(queries, makeBounds(
			rng.Float64()*1200-600,
			rng.Float64()*1200-600,
			5+rng.Float64()*250,
			5+rng.Float64()*250,
		))
	}

	var shOut, shOut2, qtOut []int
	for qi, area := range queries {
		want := bruteQuery(items, area)

		shOut = sh.Query(area, shOut[:0])
		shOut2 = sh.Query(area, shOut2[:0])
		if !slices.Equal(shOut, shOut2) {
			t.Fatalf("query %d: Hash order not deterministic: %v vs %v", qi, shOut, shOut2)
		}
		qtOut = qt.Query(area, qtOut[:0])

		slices.Sort(shOut)
		slices.Sort(qtOut)
		if !slices.Equal(shOut, want) {
			t.Fatalf("query %d (%+v): Hash got %d items, want %d", qi, area, len(shOut), len(want))
		}
		if !slices.Equal(qtOut, want) {
			t.Fatalf("query %d (%+v): Quadtree got %d items, want %d", qi, area, len(qtOut), len(want))
		}
	}

	points := []Point{
		{X: -500, Y: -500},
		{X: 0, Y: 0},
		{X: 64, Y: 64},
		{X: 128, Y: 64},
		{X: 720, Y: 720},
		{X: 500, Y: 500},
	}
	for range 100 {
		points = append(points, Point{
			X: rng.Float64()*1200 - 600,
			Y: rng.Float64()*1200 - 600,
		})
	}
	for pi, pt := range points {
		want := bruteQueryPoint(items, pt)
		shOut = sh.QueryPoint(pt, shOut[:0])
		qtOut = qt.QueryPoint(pt, qtOut[:0])
		slices.Sort(shOut)
		slices.Sort(qtOut)
		if !slices.Equal(shOut, want) {
			t.Fatalf("point %d (%+v): Hash got %v, want %v", pi, pt, shOut, want)
		}
		if !slices.Equal(qtOut, want) {
			t.Fatalf("point %d (%+v): Quadtree got %v, want %v", pi, pt, qtOut, want)
		}
	}
}

func TestHashDefaultsUpdateRemoveAndQueryPairs(t *testing.T) {
	for _, invalid := range []float64{0, -10, math.NaN(), math.Inf(1), math.Inf(-1)} {
		if got := NewHash[int](invalid).CellSize(); got != defaultSpatialCellSize {
			t.Fatalf("NewHash(%v).CellSize() = %v, want %v", invalid, got, defaultSpatialCellSize)
		}
	}

	rng := rand.New(rand.NewPCG(77, 88))
	sh := NewHash[int](32)
	if sh.CellSize() != 32 {
		t.Fatalf("CellSize = %v, want 32", sh.CellSize())
	}

	active := make(map[int]Bounds)
	for i := range 250 {
		b := makeBounds(
			rng.Float64()*400-200,
			rng.Float64()*400-200,
			10+rng.Float64()*90,
			10+rng.Float64()*90,
		)
		sh.Insert(i, b)
		active[i] = b
	}

	for i := 0; i < 250; i += 5 {
		sh.Remove(i)
		delete(active, i)
	}
	sh.Remove(99999) // absent remove is a no-op

	for id, b := range active {
		if id%3 == 0 {
			b.Origin.X += 1 // likely same cell fast path
		} else if id%3 == 1 {
			b.Origin.X = rng.Float64()*400 - 200
			b.Origin.Y = rng.Float64()*400 - 200
		}
		sh.Update(id, b)
		active[id] = b
	}
	// Update on an absent ID inserts it.
	extra := makeBounds(15, 15, 25, 25)
	sh.Update(1000, extra)
	active[1000] = extra

	if sh.Len() != len(active) {
		t.Fatalf("Len=%d, want %d", sh.Len(), len(active))
	}

	type pair struct{ a, b int }
	norm := func(a, b int) pair {
		if a > b {
			return pair{b, a}
		}
		return pair{a, b}
	}

	ids := make([]int, 0, len(active))
	for id := range active {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	wantPairs := make(map[pair]struct{})
	for i := range ids {
		for j := i + 1; j < len(ids); j++ {
			if Intersects(active[ids[i]], active[ids[j]]) {
				wantPairs[pair{ids[i], ids[j]}] = struct{}{}
			}
		}
	}

	gotPairs := make(map[pair]struct{})
	sh.QueryPairs(func(a, b int) {
		if a == b {
			t.Fatalf("self-pair emitted: %d", a)
		}
		p := norm(a, b)
		if _, dup := gotPairs[p]; dup {
			t.Fatalf("duplicate pair emitted: %+v", p)
		}
		gotPairs[p] = struct{}{}
	})
	if !reflect.DeepEqual(gotPairs, wantPairs) {
		t.Fatalf("QueryPairs mismatch: got %d pairs, want %d", len(gotPairs), len(wantPairs))
	}

	pairCount := 0
	allocs := testing.AllocsPerRun(20, func() {
		pairCount = 0
		sh.QueryPairs(func(_, _ int) { pairCount++ })
	})
	if allocs != 0 {
		t.Fatalf("QueryPairs allocated %.1f times/run, want 0", allocs)
	}
	if pairCount != len(wantPairs) {
		t.Fatalf("QueryPairs counted %d, want %d", pairCount, len(wantPairs))
	}

	sh.Clear()
	if sh.Len() != 0 {
		t.Fatalf("Len after Clear=%d, want 0", sh.Len())
	}
}

func TestQuadtreeRemoveUpdateDeepClusterAndInvalidWorld(t *testing.T) {
	world := makeBounds(0, 0, 512, 512)
	qt := NewQuadtree[int](world, 4, 6)

	same := makeBounds(10, 10, 2, 2)
	for i := range 30 {
		qt.Insert(i, same)
	}
	if qt.Len() != 30 {
		t.Fatalf("Len=%d, want 30", qt.Len())
	}

	for i := range 15 {
		qt.Remove(i)
	}
	qt.Remove(999)
	far := makeBounds(400, 400, 16, 16)
	for i := 15; i < 20; i++ {
		qt.Update(i, far)
	}
	qt.Insert(19, far)
	if qt.Len() != 15 {
		t.Fatalf("Len after remove+update=%d, want 15", qt.Len())
	}

	nearHits := qt.Query(makeBounds(0, 0, 50, 50), nil)
	farHits := qt.Query(makeBounds(390, 390, 40, 40), nil)
	slices.Sort(nearHits)
	slices.Sort(farHits)
	if !slices.Equal(nearHits, []int{20, 21, 22, 23, 24, 25, 26, 27, 28, 29}) {
		t.Fatalf("nearHits=%v", nearHits)
	}
	if !slices.Equal(farHits, []int{15, 16, 17, 18, 19}) {
		t.Fatalf("farHits=%v", farHits)
	}

	qt.Clear()
	if qt.Len() != 0 {
		t.Fatalf("Len after Clear=%d, want 0", qt.Len())
	}
	if hits := qt.Query(world, nil); len(hits) != 0 {
		t.Fatalf("Query after Clear returned %v", hits)
	}

	// Non-finite or empty world bounds must never subdivide into NaN children.
	for _, badWorld := range []Bounds{
		makeBounds(0, 0, math.NaN(), 100),
		makeBounds(math.NaN(), 0, 100, 100),
		makeBounds(0, 0, math.Inf(1), 100),
		makeBounds(0, 0, 0, 0),
	} {
		bad := NewQuadtree[int](badWorld, 1, 4)
		bad.Insert(1, makeBounds(1, 1, 4, 4))
		bad.Insert(2, makeBounds(2, 2, 4, 4))
		bad.Insert(3, makeBounds(3, 3, 4, 4))
		if bad.nodes[0].divided {
			t.Fatalf("bad world %+v unexpectedly subdivided", badWorld)
		}
		got := bad.Query(makeBounds(0, 0, 10, 10), nil)
		slices.Sort(got)
		if !slices.Equal(got, []int{1, 2, 3}) {
			t.Fatalf("bad world %+v Query = %v, want [1 2 3]", badWorld, got)
		}
		circleGot := bad.QueryCircle(Point{X: 2, Y: 2}, 2, nil)
		slices.Sort(circleGot)
		if !slices.Equal(circleGot, []int{1, 2, 3}) {
			t.Fatalf("bad world %+v QueryCircle = %v, want [1 2 3]", badWorld, circleGot)
		}
	}
}

func TestQueryCircleEquivalenceOutOfWorldAndZeroRadius(t *testing.T) {
	world := makeBounds(-100, -100, 200, 200)
	sh := NewHash[int](16)
	qt := NewQuadtree[int](world, 2, 4)

	items := []rectItem{
		{1, makeBounds(-2, -2, 4, 4)},
		{2, makeBounds(8, -1, 3, 3)},
		{3, makeBounds(30, 30, 2, 2)},
		{4, makeBounds(500, 500, 10, 10)}, // outside quadtree world
		{5, makeBounds(-400, 200, 20, 20)},
		{6, makeBounds(0, 0, 0, 0)}, // degenerate empty
	}
	for _, it := range items {
		sh.Insert(it.id, it.bounds)
		qt.Insert(it.id, it.bounds)
	}

	cases := []struct {
		name   string
		center Point
		radius float64
	}{
		{"origin_r10", Point{X: 0, Y: 0}, 10},
		{"zero_radius_inside", Point{X: 0, Y: 0}, 0},
		{"zero_radius_on_max_edge", Point{X: 2, Y: 2}, 0},
		{"zero_radius_outside", Point{X: 5, Y: 5}, 0},
		{"out_of_world_circle", Point{X: 505, Y: 505}, 3},
		{"out_of_world_zero_radius", Point{X: 505, Y: 505}, 0},
		{"huge_radius", Point{X: 0, Y: 0}, 1e12},
		{"negative_radius", Point{X: 0, Y: 0}, -1},
		{"nan_radius", Point{X: 0, Y: 0}, math.NaN()},
		{"inf_radius", Point{X: 0, Y: 0}, math.Inf(1)},
		{"nan_center", Point{X: math.NaN(), Y: 0}, 10},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want := bruteQueryCircle(items, tc.center, tc.radius)
			shGot := sh.QueryCircle(tc.center, tc.radius, nil)
			qtGot := qt.QueryCircle(tc.center, tc.radius, nil)
			slices.Sort(shGot)
			slices.Sort(qtGot)
			if !slices.Equal(shGot, want) {
				t.Fatalf("Hash.QueryCircle(%+v, %v) = %v, want %v", tc.center, tc.radius, shGot, want)
			}
			if !slices.Equal(qtGot, want) {
				t.Fatalf("Quadtree.QueryCircle(%+v, %v) = %v, want %v", tc.center, tc.radius, qtGot, want)
			}
		})
	}
}

func TestHashHugeSpanQueryFallback(t *testing.T) {
	sh := NewHash[string](1)
	sh.Insert("a", makeBounds(-10, -10, 4, 4))
	sh.Insert("b", makeBounds(1e12, -1e12, 2, 2))

	// A 2e12 x 2e12 query on cellSize=1 must fall back to scanning entries
	// instead of iterating trillions of cells.
	got := sh.Query(makeBounds(-2e12, -2e12, 4e12, 4e12), nil)
	slices.Sort(got)
	if !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("huge Query = %v, want [a b]", got)
	}

	circleGot := sh.QueryCircle(Point{X: 0, Y: 0}, 2e12, nil)
	slices.Sort(circleGot)
	if !slices.Equal(circleGot, []string{"a", "b"}) {
		t.Fatalf("huge QueryCircle = %v, want [a b]", circleGot)
	}
}

func TestClampInt64BoundariesAndExtremeCoords(t *testing.T) {
	tests := []struct {
		in   float64
		want int64
	}{
		{math.Inf(-1), minCellCoord},
		{-0x1p63, minCellCoord},
		{math.Nextafter(-0x1p63, 0), -9223372036854774784},
		{0, 0},
		{math.Nextafter(0x1p63, 0), 9223372036854774784},
		{0x1p63, maxCellCoord},
		{math.Inf(1), maxCellCoord},
	}
	for _, tc := range tests {
		got := clampInt64(tc.in)
		if got != tc.want {
			t.Fatalf("clampInt64(%g) = %d, want %d", tc.in, got, tc.want)
		}
		if got == math.MinInt64 || got == math.MaxInt64 {
			t.Fatalf("clampInt64(%g) = %d must stay strictly inside (MinInt64, MaxInt64)", tc.in, got)
		}
	}

	// Extreme coordinates near +/-1e300 clamp cleanly without infinite loops.
	sh := NewHash[string](1)
	sh.Insert("pos", makeBounds(1e300, 1e300, 1e290, 1e290))
	sh.Insert("neg", makeBounds(-1e300, -1e300, 1e290, 1e290))
	if got := sh.QueryPoint(Point{X: 1e300, Y: 1e300}, nil); !slices.Equal(got, []string{"pos"}) {
		t.Fatalf("QueryPoint extreme pos = %v, want [pos]", got)
	}
	if got := sh.Query(makeBounds(1e300, 1e300, 1e290, 1e290), nil); !slices.Equal(got, []string{"pos"}) {
		t.Fatalf("Query extreme pos = %v, want [pos]", got)
	}
	if got := sh.QueryCircle(Point{X: -1e300, Y: -1e300}, 1, nil); !slices.Equal(got, []string{"neg"}) {
		t.Fatalf("QueryCircle extreme neg = %v, want [neg]", got)
	}
}

func TestFloat64CoordinatesAndLargeWorldNearest(t *testing.T) {
	const base = 1e12
	for _, cellSize := range []float64{1, 0.3} {
		sh := NewHash[string](cellSize)
		qt := NewQuadtree[string](makeBounds(base-100, -base-100, 200, 200), 2, 6)

		items := []struct {
			id string
			b  Bounds
		}{
			{"a", makeBounds(base+0.1, -base+0.1, 0.2, 0.2)},
			{"b", makeBounds(base+0.5, -base+0.5, 0.2, 0.2)},
			{"c", makeBounds(base+2.0, -base+2.0, 0.5, 0.5)},
		}
		for _, it := range items {
			sh.Insert(it.id, it.b)
			qt.Insert(it.id, it.b)
		}

		// Sub-unit precision at 1e12 (impossible in float32).
		pInsideA := Point{X: base + 0.2, Y: -base + 0.2}
		if got := sh.QueryPoint(pInsideA, nil); !slices.Equal(got, []string{"a"}) {
			t.Fatalf("cellSize=%v Hash.QueryPoint = %v, want [a]", cellSize, got)
		}
		if got := qt.QueryPoint(pInsideA, nil); !slices.Equal(got, []string{"a"}) {
			t.Fatalf("cellSize=%v Quadtree.QueryPoint = %v, want [a]", cellSize, got)
		}

		// Nearest across a non-power-of-2 cell boundary at 1e12.
		probe := Point{X: base + 0.30001, Y: -base + 0.30001}
		shID, shDist, shOK := sh.Nearest(probe, 10, nil)
		qtID, qtDist, qtOK := qt.Nearest(probe, 10, nil)
		if !shOK || !qtOK || shID != "a" || qtID != "a" || shDist != qtDist {
			t.Fatalf("cellSize=%v Nearest mismatch: hash=(%q,%v,%v) qt=(%q,%v,%v)", cellSize, shID, shDist, shOK, qtID, qtDist, qtOK)
		}
		shK := sh.KNearest(probe, 3, 10, nil, nil)
		qtK := qt.KNearest(probe, 3, 10, nil, nil)
		if !slices.Equal(shK, []string{"a", "b", "c"}) || !slices.Equal(qtK, []string{"a", "b", "c"}) {
			t.Fatalf("cellSize=%v KNearest mismatch: hash=%v qt=%v", cellSize, shK, qtK)
		}
	}
}

type nearestIndex interface {
	Insert(int, Bounds)
	Update(int, Bounds)
	Remove(int)
	Clear()
	Nearest(Point, float64, func(int) bool) (int, float64, bool)
	KNearest(Point, int, float64, func(int) bool, []int) []int
}

func makeNearestIndices() map[string]func() nearestIndex {
	return map[string]func() nearestIndex{
		"hash":     func() nearestIndex { return NewHash[int](16) },
		"quadtree": func() nearestIndex { return NewQuadtree[int](makeBounds(-200, -200, 400, 400), 8, 8) },
	}
}

func TestNearestMatchesBruteForce(t *testing.T) {
	for name, makeIndex := range makeNearestIndices() {
		t.Run(name, func(t *testing.T) {
			idx := makeIndex()
			rng := rand.New(rand.NewPCG(4, 5))
			items := make([]Bounds, 250)
			for i := range items {
				x, y := float64(rng.IntN(600)-300), float64(rng.IntN(600)-300)
				w, h := float64(rng.IntN(12)+1), float64(rng.IntN(12)+1)
				if i%47 == 0 {
					w, h = 80, 140
				}
				items[i] = makeBounds(x, y, w, h)
				idx.Insert(i, items[i])
			}
			accept := func(id int) bool { return id%3 != 0 }
			for range 200 {
				p := Point{X: float64(rng.IntN(800) - 400), Y: float64(rng.IntN(800) - 400)}
				for _, radius := range []float64{0, 15, 120, math.Inf(1)} {
					type hit struct {
						id      int
						squared float64
					}
					var hits []hit
					for id, b := range items {
						dx := max(b.Origin.X-p.X, p.X-(b.Origin.X+b.Size.Width), 0)
						dy := max(b.Origin.Y-p.Y, p.Y-(b.Origin.Y+b.Size.Height), 0)
						d2 := dx*dx + dy*dy
						if accept(id) && d2 <= radius*radius {
							hits = append(hits, hit{id, d2})
						}
					}
					slices.SortStableFunc(hits, func(a, b hit) int {
						if a.squared < b.squared {
							return -1
						}
						if a.squared > b.squared {
							return 1
						}
						return 0
					})
					id, d, ok := idx.Nearest(p, radius, accept)
					if len(hits) == 0 {
						if ok || d != 0 {
							t.Fatalf("Nearest(%v, %v) = %d, %v, %v, want no hit", p, radius, id, d, ok)
						}
					} else if !ok || id != hits[0].id || d != math.Sqrt(hits[0].squared) {
						t.Fatalf("Nearest(%v, %v) = %d, %v, %v, want %+v", p, radius, id, d, ok, hits[0])
					}
					want := []int{-1}
					for _, hit := range hits[:min(8, len(hits))] {
						want = append(want, hit.id)
					}
					if got := idx.KNearest(p, 8, radius, accept, []int{-1}); !slices.Equal(got, want) {
						t.Fatalf("KNearest(%v, %v) = %v, want %v", p, radius, got, want)
					}
				}
			}
		})
	}
}

func TestNearestInsertionOrderAndInputLimits(t *testing.T) {
	for name, makeIndex := range makeNearestIndices() {
		t.Run(name, func(t *testing.T) {
			idx := makeIndex()
			p := Point{}
			unlimited := math.Inf(1)
			if id, d, ok := idx.Nearest(p, unlimited, nil); ok || id != 0 || d != 0 {
				t.Fatalf("empty Nearest = %d, %v, %v", id, d, ok)
			}
			idx.Insert(2, makeBounds(10, -1, 2, 2))
			idx.Insert(1, makeBounds(-12, -1, 2, 2))
			idx.Remove(2)
			idx.Insert(2, makeBounds(10, -1, 2, 2))
			idx.Update(1, makeBounds(0, 10, 2, 2))
			idx.Insert(1, makeBounds(0, 10, 2, 2))
			idx.Insert(3, makeBounds(0, 0, 0, 0))
			if got := idx.KNearest(p, 5, 10, nil, nil); !slices.Equal(got, []int{1, 2}) {
				t.Fatalf("distance ties after update and reuse = %v, want [1 2]", got)
			}
			if got := idx.KNearest(p, 1, 10, nil, []int{-1}); !slices.Equal(got, []int{-1, 1}) {
				t.Fatalf("KNearest with k=1 = %v, want [-1 1]", got)
			}
			if got := idx.KNearest(p, 0, 10, nil, []int{-1}); !slices.Equal(got, []int{-1}) {
				t.Fatalf("KNearest with k=0 = %v, want [-1]", got)
			}
			for _, dist := range []float64{-1, math.NaN(), math.Inf(-1), 0} {
				if got := idx.KNearest(p, 2, dist, nil, []int{-1}); !slices.Equal(got, []int{-1}) {
					t.Fatalf("KNearest with distance %v = %v, want unchanged output", dist, got)
				}
			}
			if _, _, ok := idx.Nearest(Point{X: math.Inf(1)}, unlimited, nil); ok {
				t.Fatal("found nearest entry to non-finite point")
			}
			// 1<<55 exceeds maxRingCell*cellSize (exercising linear fallback) while
			// still distinguishing X=12 from X=2 in float64 (ULP=8).
			if id, _, ok := idx.Nearest(Point{X: 1 << 55}, unlimited, nil); !ok || id != 2 {
				t.Fatalf("faraway Nearest = %d, %v, want 2, true", id, ok)
			}
			idx.Clear()
			if got := idx.KNearest(p, 5, unlimited, nil, nil); len(got) != 0 {
				t.Fatalf("KNearest after Clear = %v, want empty", got)
			}
		})
	}
}

func TestZeroAllocSteadyState(t *testing.T) {
	rng := rand.New(rand.NewPCG(1234, 5678))
	world := makeBounds(0, 0, 2048, 2048)
	items := make([]rectItem, 1000)
	for i := range items {
		items[i] = rectItem{
			id: i,
			bounds: makeBounds(
				rng.Float64()*2000,
				rng.Float64()*2000,
				8+rng.Float64()*32,
				8+rng.Float64()*32,
			),
		}
	}
	queryArea := makeBounds(600, 600, 300, 300)

	sh := NewHash[int](64)
	qt := NewQuadtree[int](world, 8, 8)
	out := make([]int, 0, 1024)

	for range 2 {
		sh.Clear()
		qt.Clear()
		for _, it := range items {
			sh.Insert(it.id, it.bounds)
			qt.Insert(it.id, it.bounds)
		}
		out = sh.Query(queryArea, out[:0])
		out = qt.Query(queryArea, out[:0])
		out = sh.KNearest(Point{X: 700, Y: 700}, 8, 120, nil, out[:0])
		out = qt.KNearest(Point{X: 700, Y: 700}, 8, 120, nil, out[:0])
	}

	if got := testing.AllocsPerRun(20, func() {
		sh.Clear()
		for _, it := range items {
			sh.Insert(it.id, it.bounds)
		}
		out = sh.Query(queryArea, out[:0])
	}); got != 0 {
		t.Fatalf("Hash Clear+Insert(1000)+Query allocated %.1f times/run, want 0", got)
	}

	if got := testing.AllocsPerRun(20, func() {
		qt.Clear()
		for _, it := range items {
			qt.Insert(it.id, it.bounds)
		}
		out = qt.Query(queryArea, out[:0])
	}); got != 0 {
		t.Fatalf("Quadtree Clear+Insert(1000)+Query allocated %.1f times/run, want 0", got)
	}

	if got := testing.AllocsPerRun(50, func() {
		sh.Nearest(Point{X: 700, Y: 700}, 120, nil)
		out = sh.KNearest(Point{X: 700, Y: 700}, 8, 120, nil, out[:0])
	}); got != 0 {
		t.Fatalf("Hash Nearest+KNearest allocated %.1f times/run, want 0", got)
	}

	if got := testing.AllocsPerRun(50, func() {
		qt.Nearest(Point{X: 700, Y: 700}, 120, nil)
		out = qt.KNearest(Point{X: 700, Y: 700}, 8, 120, nil, out[:0])
	}); got != 0 {
		t.Fatalf("Quadtree Nearest+KNearest allocated %.1f times/run, want 0", got)
	}
}

func TestIntersectsAndContainsEdgeCases(t *testing.T) {
	a := makeBounds(0, 0, 10, 10)
	cases := []struct {
		name string
		b    Bounds
		want bool
	}{
		{"overlap", makeBounds(5, 5, 10, 10), true},
		{"contained", makeBounds(2, 2, 3, 3), true},
		{"touchRight", makeBounds(10, 0, 10, 10), false},
		{"touchBottom", makeBounds(0, 10, 10, 10), false},
		{"touchLeft", makeBounds(-10, 0, 10, 10), false},
		{"disjoint", makeBounds(20, 20, 5, 5), false},
		{"zeroWidth", makeBounds(5, 5, 0, 5), false},
		{"negHeight", makeBounds(5, 5, 5, -5), false},
		{"nan", makeBounds(math.NaN(), 0, 5, 5), false},
		{"infWidth", makeBounds(0, 0, math.Inf(1), 5), false},
		{"overflowEdge", makeBounds(math.MaxFloat64, 0, math.MaxFloat64, 5), false},
	}
	for _, tc := range cases {
		if got := Intersects(a, tc.b); got != tc.want {
			t.Errorf("%s: Intersects=%v, want %v", tc.name, got, tc.want)
		}
		if got := Intersects(tc.b, a); got != tc.want {
			t.Errorf("%s (swapped): Intersects=%v, want %v", tc.name, got, tc.want)
		}
	}

	if !a.Contains(Point{X: 0, Y: 0}) || !a.Contains(Point{X: 9.999, Y: 9.999}) {
		t.Fatal("Bounds.Contains missed interior/origin points")
	}
	for _, p := range []Point{{X: 10, Y: 5}, {X: 5, Y: 10}, {X: -0.001, Y: 5}, {X: math.NaN(), Y: 5}} {
		if a.Contains(p) {
			t.Fatalf("Bounds.Contains(%+v) = true, want false", p)
		}
	}
}
