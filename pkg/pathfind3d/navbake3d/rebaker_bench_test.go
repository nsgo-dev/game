package navbake3d_test

import (
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/pathfind3d/navbake3d"
	"github.com/nsgo-dev/game/pkg/world3d"
)

// BenchmarkBakeTileIndexed bakes the same 32 m tile alone and in a level with a million
// unrelated triangles, so the gate fails a BakeTile that walks the whole level again.
func BenchmarkBakeTileIndexed(b *testing.B) {
	for _, tc := range []struct {
		name      string
		unrelated int
	}{
		{"alone", 0},
		{"million", 1_000_000},
	} {
		b.Run(tc.name, func(b *testing.B) {
			var g navbake3d.Geometry
			g.AddMesh([]math3d.Vec3{
				{}, {Z: 32}, {X: 32, Z: 32},
				{}, {X: 32, Z: 32}, {X: 32},
			}, nil, math3d.Mat4Identity(), 1)
			if tc.unrelated > 0 {
				positions := make([]math3d.Vec3, 0, 3*tc.unrelated)
				for i := range tc.unrelated {
					x := 100 + float32(i%1000)*0.9
					z := 100 + float32(i/1000)*0.9
					positions = append(positions,
						math3d.Vec3{X: x, Y: 50, Z: z},
						math3d.Vec3{X: x, Y: 50, Z: z + 0.5},
						math3d.Vec3{X: x + 0.5, Y: 50, Z: z},
					)
				}
				g.AddMesh(positions, nil, math3d.Mat4Identity(), 1)
			}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := navbake3d.BakeTile(&g, rebakeSettings, rebakeAgent, world3d.ChunkCoord{}, 32, math3d.Vec3{}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
