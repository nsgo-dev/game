package sprite

import (
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/math2d"
	"github.com/nsgo-dev/nsgo/core"
)

func polygonSignedArea(pts []math2d.Vec2) float64 {
	sum := 0.0
	for i := range pts {
		a := pts[i]
		b := pts[(i+1)%len(pts)]
		sum += float64(a.X)*float64(b.Y) - float64(b.X)*float64(a.Y)
	}
	return 0.5 * sum
}

func trianglesTotalArea(pts []math2d.Vec2, tris []int) float64 {
	total := 0.0
	for i := 0; i+2 < len(tris); i += 3 {
		a, b, c := pts[tris[i]], pts[tris[i+1]], pts[tris[i+2]]
		area := 0.5 * math.Abs(float64(b.X-a.X)*float64(c.Y-a.Y)-float64(b.Y-a.Y)*float64(c.X-a.X))
		total += area
	}
	return total
}

func TestTriangulateConcaveAndSelfTouching(t *testing.T) {
	cases := []struct {
		name     string
		pts      []math2d.Vec2
		wantArea float64
	}{
		{
			name: "concave_L_shape_CW",
			pts: []math2d.Vec2{
				{X: 0, Y: 0}, {X: 100, Y: 0}, {X: 100, Y: 30},
				{X: 30, Y: 30}, {X: 30, Y: 100}, {X: 0, Y: 100},
			},
			wantArea: 100*30 + 30*70,
		},
		{
			name: "concave_L_shape_CCW",
			pts: []math2d.Vec2{
				{X: 0, Y: 0}, {X: 0, Y: 100}, {X: 30, Y: 100},
				{X: 30, Y: 30}, {X: 100, Y: 30}, {X: 100, Y: 0},
			},
			wantArea: 100*30 + 30*70,
		},
		{
			name: "concave_star_5_point",
			pts: func() []math2d.Vec2 {
				var out []math2d.Vec2
				for i := range 10 {
					ang := float64(i) * math.Pi / 5
					r := 50.0
					if i%2 == 1 {
						r = 20.0
					}
					out = append(out, math2d.Vec2{
						X: float32(50 + r*math.Cos(ang)),
						Y: float32(50 + r*math.Sin(ang)),
					})
				}
				return out
			}(),
			wantArea: -1, // compare against |polygonSignedArea|
		},
		{
			name: "concave_C_comb",
			pts: []math2d.Vec2{
				{X: 0, Y: 0}, {X: 100, Y: 0}, {X: 100, Y: 20},
				{X: 20, Y: 20}, {X: 20, Y: 40}, {X: 80, Y: 40},
				{X: 80, Y: 60}, {X: 20, Y: 60}, {X: 20, Y: 80},
				{X: 100, Y: 80}, {X: 100, Y: 100}, {X: 0, Y: 100},
			},
			wantArea: 100*100 - 80*20 - 80*20 - 20*20,
		},
		{
			name: "self_touching_pinch_two_lobes",
			// Two triangles touching at vertex (50, 50) with same CW winding.
			pts: []math2d.Vec2{
				{X: 0, Y: 0}, {X: 100, Y: 0}, {X: 50, Y: 50},
				{X: 100, Y: 100}, {X: 0, Y: 100}, {X: 50, Y: 50},
			},
			wantArea: 0.5*100*50 + 0.5*100*50,
		},
		{
			name: "self_touching_keyhole_box",
			// Outer 100x100 square with a 40x40 inner square hole bridged at (70, 30) -> (100, 0).
			pts: []math2d.Vec2{
				{X: 0, Y: 0}, {X: 100, Y: 0},
				{X: 70, Y: 30}, {X: 30, Y: 30}, {X: 30, Y: 70}, {X: 70, Y: 70}, {X: 70, Y: 30},
				{X: 100, Y: 0}, {X: 100, Y: 100}, {X: 0, Y: 100},
			},
			wantArea: 100*100 - 40*40,
		},
		{
			name: "collinear_and_duplicate_vertices",
			pts: []math2d.Vec2{
				{X: 0, Y: 0}, {X: 0, Y: 0}, {X: 50, Y: 0}, {X: 100, Y: 0},
				{X: 100, Y: 50}, {X: 100, Y: 100}, {X: 0, Y: 100}, {X: 0, Y: 0},
			},
			wantArea: 10000,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tris := triangulatePolygon(tc.pts, nil)
			if len(tris) < 3 || len(tris)%3 != 0 {
				t.Fatalf("triangulatePolygon returned %d indices, want positive multiple of 3", len(tris))
			}
			want := tc.wantArea
			if want < 0 {
				want = math.Abs(polygonSignedArea(tc.pts))
			}
			got := trianglesTotalArea(tc.pts, tris)
			if math.Abs(got-want) > 1e-2 {
				t.Fatalf("triangulated area = %v, want %v (tris=%v)", got, want, tris)
			}
		})
	}
}

func TestTriangulateDegenerateAndSelfIntersectingTerminate(t *testing.T) {
	cases := []struct {
		name string
		pts  []math2d.Vec2
	}{
		{name: "empty", pts: nil},
		{name: "two_points", pts: []math2d.Vec2{{X: 0, Y: 0}, {X: 10, Y: 10}}},
		{name: "all_collinear", pts: []math2d.Vec2{{X: 0, Y: 0}, {X: 10, Y: 0}, {X: 20, Y: 0}, {X: 30, Y: 0}}},
		{name: "all_identical", pts: []math2d.Vec2{{X: 5, Y: 5}, {X: 5, Y: 5}, {X: 5, Y: 5}, {X: 5, Y: 5}}},
		{name: "nan_point", pts: []math2d.Vec2{{X: 0, Y: 0}, {X: float32(math.NaN()), Y: 10}, {X: 10, Y: 10}}},
		{name: "inf_point", pts: []math2d.Vec2{{X: 0, Y: 0}, {X: float32(math.Inf(1)), Y: 10}, {X: 10, Y: 10}}},
		{name: "bowtie_self_intersecting", pts: []math2d.Vec2{{X: 0, Y: 0}, {X: 100, Y: 100}, {X: 100, Y: 0}, {X: 0, Y: 100}}},
		{name: "twisted_star", pts: []math2d.Vec2{{X: 0, Y: 0}, {X: 100, Y: 50}, {X: 0, Y: 100}, {X: 80, Y: 0}, {X: 80, Y: 100}}},
		{name: "over_max_points", pts: make([]math2d.Vec2, maxMeshPoints+1)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tris := triangulatePolygon(tc.pts, nil)
			if len(tris)%3 != 0 {
				t.Fatalf("indices length %d not divisible by 3", len(tris))
			}
		})
	}
}

func TestLineAndPolygonCacheInvalidationCounts(t *testing.T) {
	l := &Line{
		Points: []math2d.Vec2{{X: 0, Y: 0}, {X: 50, Y: 0}, {X: 100, Y: 50}},
		Width:  10,
	}
	d := core.NewDrawing(nil)
	l.Draw(d)
	if l.cache.rebuilds != 1 {
		t.Fatalf("initial rebuilds = %d, want 1", l.cache.rebuilds)
	}
	l.Draw(d)
	_ = l.Vertices()
	_ = l.Bounds()
	if l.cache.rebuilds != 1 {
		t.Fatalf("unchanged rebuilds = %d, want 1", l.cache.rebuilds)
	}
	// Mutating a point in place must invalidate the cache.
	l.Points[1].Y = 20
	l.Draw(d)
	if l.cache.rebuilds != 2 {
		t.Fatalf("after in-place point mutation rebuilds = %d, want 2", l.cache.rebuilds)
	}
	// Changing styling must invalidate.
	l.Joint = LineJointRound
	l.Draw(d)
	if l.cache.rebuilds != 3 {
		t.Fatalf("after joint change rebuilds = %d, want 3", l.cache.rebuilds)
	}

	p := &Polygon{
		Points: []math2d.Vec2{{X: 0, Y: 0}, {X: 40, Y: 0}, {X: 40, Y: 40}, {X: 0, Y: 40}},
		Color:  core.RGB(0x44aa88),
	}
	p.Draw(d)
	if p.cache.rebuilds != 1 {
		t.Fatalf("polygon initial rebuilds = %d, want 1", p.cache.rebuilds)
	}
	p.Draw(d)
	_ = p.Vertices()
	_ = p.Bounds()
	if p.cache.rebuilds != 1 {
		t.Fatalf("polygon unchanged rebuilds = %d, want 1", p.cache.rebuilds)
	}
	p.Points[2].X = 60
	p.Draw(d)
	if p.cache.rebuilds != 2 {
		t.Fatalf("polygon after point mutation rebuilds = %d, want 2", p.cache.rebuilds)
	}
	p.Invert = true
	p.Draw(d)
	if p.cache.rebuilds != 3 {
		t.Fatalf("polygon after invert toggle rebuilds = %d, want 3", p.cache.rebuilds)
	}
}
