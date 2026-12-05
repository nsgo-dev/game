package render3d_test

import (
	"errors"
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/nsgo/core"
	"testing"
)

func TestMeshGenerateNormalsAndTangents(t *testing.T) {
	m := render3d.Mesh{Positions: []math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}}, UVs: []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1}}}
	if err := m.GenerateNormals(true, 0); err != nil {
		t.Fatal(err)
	}
	if m.Normals[0].Z < .99 {
		t.Fatal(m.Normals)
	}
	if err := m.GenerateTangents(); err != nil {
		t.Fatal(err)
	}
	if len(m.Tangents) != 3 {
		t.Fatal("tangents missing")
	}
}

func TestMeshGenerateNormalsSplitsCreases(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}, {Z: 1}},
		Indices:   []uint32{0, 1, 2, 0, 3, 1},
	}
	if err := m.GenerateNormals(true, 45); err != nil {
		t.Fatal(err)
	}
	if len(m.Positions) != 6 {
		t.Fatalf("split vertex count = %d, want 6", len(m.Positions))
	}
	if m.Normals[0].Z < .99 || m.Normals[3].Y < .99 {
		t.Fatalf("crease normals = %v and %v", m.Normals[0], m.Normals[3])
	}

	m = render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}, {Z: 1}},
		Indices:   []uint32{0, 1, 2, 0, 3, 1},
	}
	if err := m.GenerateNormals(true, 120); err != nil {
		t.Fatal(err)
	}
	if len(m.Positions) != 4 {
		t.Fatalf("smooth vertex count = %d, want 4", len(m.Positions))
	}
	if m.Normals[0].Z < .6 || m.Normals[0].Y < .6 {
		t.Fatalf("averaged normal = %v", m.Normals[0])
	}
}

func TestMeshGenerateNormalsCreaseCopiesAttributes(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}, {Z: 1}},
		UVs:       []math3d.Vec2{{X: .1}, {X: .2}, {X: .3}, {X: .4}},
		Colors:    []core.Color{0x11111111, 0x22222222, 0x33333333, 0x44444444},
		Tangents:  []math3d.Vec4{{X: 1, W: 1}, {Y: 1, W: 1}, {Z: 1, W: -1}, {X: -1, W: -1}},
		UV2s:      []math3d.Vec2{{Y: .1}, {Y: .2}, {Y: .3}, {Y: .4}},
		Indices:   []uint32{0, 1, 2, 0, 3, 1},
	}
	original := append([]uint32(nil), m.Indices...)
	before := m
	if err := m.GenerateNormals(true, 45); err != nil {
		t.Fatal(err)
	}
	if err := m.Validate(); err != nil {
		t.Fatalf("split mesh is invalid: %v", err)
	}
	if len(m.Positions) != 6 {
		t.Fatalf("split vertex count = %d, want 6", len(m.Positions))
	}
	wantNormal := []math3d.Vec3{{Z: 1}, {Y: 1}}
	for i, got := range m.Indices {
		from := original[i]
		if m.Positions[got] != before.Positions[from] || m.UVs[got] != before.UVs[from] || m.Colors[got] != before.Colors[from] || m.Tangents[got] != before.Tangents[from] || m.UV2s[got] != before.UV2s[from] {
			t.Errorf("corner %d: vertex %d does not carry the attributes of vertex %d", i, got, from)
		}
		if n := m.Normals[got]; n.Dot(wantNormal[i/3]) < .99 {
			t.Errorf("corner %d: normal = %v, want %v", i, n, wantNormal[i/3])
		}
	}
}

// creaseFan returns an indexed open fan around vertex 0: face k is (0, k+1, k+2) over the given rim points.
func creaseFan(rim ...math3d.Vec3) render3d.Mesh {
	m := render3d.Mesh{Positions: append([]math3d.Vec3{{}}, rim...)}
	for k := uint32(1); k+1 < uint32(len(m.Positions)); k++ {
		m.Indices = append(m.Indices, 0, k, k+1)
	}
	return m
}

// centerNormals returns, per face of the original fan, the normal at the corner that was vertex 0, and how many distinct vertices those corners use.
func centerNormals(m render3d.Mesh, faces []int) ([]math3d.Vec3, int) {
	normals := make([]math3d.Vec3, len(faces))
	used := map[uint32]bool{}
	for slot, face := range faces {
		for corner := range 3 {
			index := m.Indices[slot*3+corner]
			if m.Positions[index] == (math3d.Vec3{}) {
				normals[face] = m.Normals[index]
				used[index] = true
			}
		}
	}
	return normals, len(used)
}

func TestMeshGenerateNormalsCreaseIgnoresFaceOrder(t *testing.T) {
	// Faces 0-1 and 1-2 meet at about 39 and 32 degrees, while faces 0 and 2 are 48.5 degrees apart: with a 45 degree limit the edges join all three, whatever face comes first.
	fan := creaseFan(math3d.Vec3{X: 1}, math3d.Vec3{Y: 1}, math3d.Vec3{X: -1, Z: .8}, math3d.Vec3{X: -1, Y: -1})
	var want []math3d.Vec3
	for _, order := range [][]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		m := render3d.Mesh{Positions: append([]math3d.Vec3(nil), fan.Positions...)}
		for _, face := range order {
			m.Indices = append(m.Indices, fan.Indices[face*3:face*3+3]...)
		}
		if err := m.GenerateNormals(true, 45); err != nil {
			t.Fatal(err)
		}
		got, copies := centerNormals(m, order)
		if copies != 1 || len(m.Positions) != len(fan.Positions) {
			t.Fatalf("order %v: center split into %d vertices, %d positions; want no split", order, copies, len(m.Positions))
		}
		if want == nil {
			want = got
			continue
		}
		for face := range got {
			if got[face].Sub(want[face]).Len() > 1e-5 {
				t.Fatalf("order %v: face %d normal = %v, want %v", order, face, got[face], want[face])
			}
		}
	}
}

func TestMeshGenerateNormalsCreaseKeepsRidgeSidesApart(t *testing.T) {
	// Faces 0 and 3 are parallel but only meet through faces 1 and 2, which are creased from both, so each face needs its own copy of the center vertex.
	m := creaseFan(math3d.Vec3{X: 1}, math3d.Vec3{X: 1, Y: 1}, math3d.Vec3{Y: 1, Z: 1}, math3d.Vec3{X: -1, Y: 1}, math3d.Vec3{X: -1})
	if err := m.GenerateNormals(true, 45); err != nil {
		t.Fatal(err)
	}
	if _, copies := centerNormals(m, []int{0, 1, 2, 3}); copies != 4 {
		t.Fatalf("center split into %d vertices, want 4", copies)
	}
}

func TestMeshGenerateNormalsCreaseSkipsDegenerateFaces(t *testing.T) {
	// Face 0 is a zero-area sliver along the X axis that comes first at vertices 0 and 1.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}, {Z: 1}, {X: 2}},
		Indices:   []uint32{0, 1, 4, 0, 1, 2, 0, 3, 1},
	}
	if err := m.GenerateNormals(true, 45); err != nil {
		t.Fatal(err)
	}
	if len(m.Positions) != 7 {
		t.Fatalf("vertex count = %d, want 7 (vertices 0 and 1 split once each)", len(m.Positions))
	}
	for i, index := range m.Indices[3:] {
		if n := m.Normals[index]; math.Abs(float64(n.Len())-1) > 1e-5 {
			t.Errorf("corner %d of a real face: normal = %v, want unit length", i+3, n)
		}
	}
	if m.Indices[0] != 0 || m.Indices[1] != 1 {
		t.Errorf("degenerate face moved to %v, want it on the original vertices", m.Indices[:3])
	}
}

func TestMeshGenerateTangentsFollowsUV(t *testing.T) {
	// U runs along +Y and V along -X, so the tangent must point along +Y, not along an arbitrary axis.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}, {X: -1, Y: 0, Z: 0}},
		UVs:       []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1}},
	}
	if err := m.GenerateTangents(); err != nil {
		t.Fatal(err)
	}
	for i, tg := range m.Tangents {
		if tg.Y < .99 || tg.W != 1 {
			t.Fatalf("tangent %d = %v, want +Y with W = 1", i, tg)
		}
	}

	// Mirroring V flips the handedness.
	m.UVs = []math3d.Vec2{{X: 0, Y: 1}, {X: 1, Y: 1}, {X: 0, Y: 0}}
	m.Tangents = nil
	if err := m.GenerateTangents(); err != nil {
		t.Fatal(err)
	}
	for i, tg := range m.Tangents {
		if tg.Y < .99 || tg.W != -1 {
			t.Fatalf("mirrored tangent %d = %v, want +Y with W = -1", i, tg)
		}
	}
}

func TestMeshGenerateTangentsDegenerateUVAndInvalidMesh(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}},
		UVs:       make([]math3d.Vec2, 3),
	}
	if err := m.GenerateTangents(); err != nil {
		t.Fatal(err)
	}
	for i, tg := range m.Tangents {
		n := m.Normals[i]
		if d := tg.X*n.X + tg.Y*n.Y + tg.Z*n.Z; d > 1e-5 || d < -1e-5 || tg.W != 1 {
			t.Fatalf("fallback tangent %d = %v is not orthogonal to %v with W = 1", i, tg, n)
		}
	}
	bad := render3d.Mesh{Positions: m.Positions, UVs: m.UVs, Normals: m.Normals, Indices: []uint32{0, 1, 7}}
	if err := bad.GenerateTangents(); !errors.Is(err, render3d.ErrInvalidMesh) {
		t.Fatalf("out-of-range index error = %v, want ErrInvalidMesh", err)
	}
}

func TestMeshValidateRejectsNonFiniteExtendedAttributes(t *testing.T) {
	base := []math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}}
	nan := float32(math.NaN())
	for name, m := range map[string]render3d.Mesh{
		"tangent": {Positions: base, Tangents: []math3d.Vec4{{X: 1, W: 1}, {X: nan, W: 1}, {X: 1, W: 1}}},
		"uv2":     {Positions: base, UV2s: []math3d.Vec2{{}, {X: nan}, {}}},
	} {
		if err := m.Validate(); !errors.Is(err, render3d.ErrInvalidMesh) {
			t.Errorf("%s: error = %v, want ErrInvalidMesh", name, err)
		}
	}
}
