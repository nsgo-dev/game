package lightbake_test

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// assertNoChartOverlapAndPadding checks that every chart rect lies inside [padding, W-padding] x [padding, H-padding]
// and every pair of distinct chart rects is separated by at least padding texels horizontally or vertically.
func assertNoChartOverlapAndPadding(t *testing.T, name string, res lightbake.UnwrapResult, padding int) {
	t.Helper()
	if len(res.Charts) == 0 {
		t.Fatalf("%s: expected at least 1 chart", name)
	}
	for i, c := range res.Charts {
		rc := c.Rect
		if rc.W <= 0 || rc.H <= 0 {
			t.Fatalf("%s: chart %d has non-positive rect %+v", name, i, rc)
		}
		if rc.X < padding || rc.Y < padding || rc.X+rc.W > res.Width-padding || rc.Y+rc.H > res.Height-padding {
			t.Errorf("%s: chart %d rect %+v violates border padding %d inside %dx%d", name, i, rc, padding, res.Width, res.Height)
		}
		for j := i + 1; j < len(res.Charts); j++ {
			o := res.Charts[j].Rect
			sepX := rc.X+rc.W+padding <= o.X || o.X+o.W+padding <= rc.X
			sepY := rc.Y+rc.H+padding <= o.Y || o.Y+o.H+padding <= rc.Y
			if !sepX && !sepY {
				t.Errorf("%s: charts %d (%+v) and %d (%+v) violate padding %d (overlap or too close)", name, i, rc, j, o, padding)
			}
		}
	}
	for i, uv := range res.UV2 {
		if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) || uv.X < 0 || uv.X > 1 || uv.Y < 0 || uv.Y > 1 {
			t.Fatalf("%s: UV2[%d] = %v out of [0, 1]", name, i, uv)
		}
	}
}

func TestUV2UnwrapNoOverlapAndPaddingRespected(t *testing.T) {
	const padding = 3
	shapes := []string{"box", "plane", "sphere", "cylinder", "capsule"}
	for _, shape := range shapes {
		t.Run(shape, func(t *testing.T) {
			m, err := scenemodel.PrimitiveMesh(shape)
			if err != nil {
				t.Fatalf("PrimitiveMesh(%s): %v", shape, err)
			}
			world := math3d.Scale(math3d.Vec3{X: 2, Y: 2, Z: 2})
			res1, err := lightbake.UnwrapMesh(m, world, 8, padding, 256)
			if err != nil {
				t.Fatalf("UnwrapMesh(%s): %v", shape, err)
			}
			assertNoChartOverlapAndPadding(t, shape, res1, padding)

			// Determinism: a second run must produce bit-identical UV2s and chart rects.
			res2, err := lightbake.UnwrapMesh(m, world, 8, padding, 256)
			if err != nil {
				t.Fatalf("UnwrapMesh(%s) second: %v", shape, err)
			}
			if res1.Width != res2.Width || res1.Height != res2.Height || res1.PerCorner != res2.PerCorner {
				t.Fatalf("%s: non-deterministic grid/PerCorner", shape)
			}
			if !slices.Equal(res1.UV2, res2.UV2) {
				t.Fatalf("%s: UV2 output is not deterministic", shape)
			}
			if len(res1.Charts) != len(res2.Charts) {
				t.Fatalf("%s: chart count mismatch %d vs %d", shape, len(res1.Charts), len(res2.Charts))
			}
			for i := range res1.Charts {
				if res1.Charts[i].Rect != res2.Charts[i].Rect {
					t.Fatalf("%s: chart %d rect mismatch %+v vs %+v", shape, i, res1.Charts[i].Rect, res2.Charts[i].Rect)
				}
			}
		})
	}
}

func TestUV2UnwrapSharedVertexCubeSplitsSeams(t *testing.T) {
	// 8-vertex indexed cube where every corner vertex is shared by 3 perpendicular faces -> must split seams (PerCorner=true).
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -1, Y: -1, Z: -1}, {X: 1, Y: -1, Z: -1}, {X: 1, Y: 1, Z: -1}, {X: -1, Y: 1, Z: -1},
			{X: -1, Y: -1, Z: 1}, {X: 1, Y: -1, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: -1, Y: 1, Z: 1},
		},
		Indices: []uint32{
			4, 5, 6, 4, 6, 7, // +Z
			1, 0, 3, 1, 3, 2, // -Z
			5, 1, 2, 5, 2, 6, // +X
			0, 4, 7, 0, 7, 3, // -X
			7, 6, 2, 7, 2, 3, // +Y
			0, 1, 5, 0, 5, 4, // -Y
		},
	}
	res, err := lightbake.UnwrapMesh(m, math3d.Mat4Identity(), 8, 2, 128)
	if err != nil {
		t.Fatalf("UnwrapMesh: %v", err)
	}
	if !res.PerCorner {
		t.Fatalf("expected PerCorner=true for 8-vertex shared cube, got false")
	}
	if len(res.UV2) != len(m.Indices) {
		t.Fatalf("len(UV2) = %d, want %d", len(res.UV2), len(m.Indices))
	}
	if len(res.Charts) != 6 {
		t.Fatalf("expected 6 face charts for cube, got %d", len(res.Charts))
	}
	assertNoChartOverlapAndPadding(t, "shared-cube", res, 2)
}
