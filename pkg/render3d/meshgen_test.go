package render3d_test

import (
	"errors"
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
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
