package scenemodel

import (
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
)

func TestGenerateFurMeshDeterministic(t *testing.T) {
	base := render3d.Mesh{Positions: []math3d.Vec3{{X: 0, Y: 0, Z: 0}}, Normals: []math3d.Vec3{{X: 0, Y: 1, Z: 0}}}
	f := sceneformat.FurDoc{Version: 2, Count: 3, Seed: 7, Length: 1, RootWidth: .2, Segments: 2}
	a, err := GenerateFurMesh(base, f)
	if err != nil {
		t.Fatal(err)
	}
	b, err := GenerateFurMesh(base, f)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Positions) != 18 || len(a.Indices) != 36 {
		t.Fatalf("sizes = %d/%d", len(a.Positions), len(a.Indices))
	}
	for i := range a.Positions {
		if a.Positions[i] != b.Positions[i] {
			t.Fatalf("position %d differs", i)
		}
	}
	if err := a.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestGenerateFurMeshRejectsInvalid(t *testing.T) {
	_, err := GenerateFurMesh(render3d.Mesh{}, sceneformat.FurDoc{Version: 2, Count: 1, Length: 1, Segments: 1})
	if err == nil {
		t.Fatal("expected invalid base error")
	}
}

func TestGenerateFurMeshUsesRootNormal(t *testing.T) {
	base := render3d.Mesh{Positions: []math3d.Vec3{{X: 0}, {X: 10}}, Normals: []math3d.Vec3{{Y: 1}, {X: 1}}}
	mesh, err := GenerateFurMesh(base, sceneformat.FurDoc{Version: 2, Count: 1, Seed: 1, Length: 1, RootWidth: .1, Segments: 1})
	if err != nil {
		t.Fatal(err)
	}
	// Seed 1 selects the second root; its strand must point along +X.
	if mesh.Positions[2].X <= 10 || mesh.Positions[2].Y != 0 {
		t.Fatalf("root normal mismatch: %+v", mesh.Positions[2])
	}
}

func TestGenerateFurMeshRejectsInvalidVariation(t *testing.T) {
	base := render3d.Mesh{Positions: []math3d.Vec3{{}}}
	_, err := GenerateFurMesh(base, sceneformat.FurDoc{Version: 2, Count: 1, Length: 1, Segments: 1, LengthVariation: 2})
	if err == nil {
		t.Fatal("expected invalid variation error")
	}
}

func TestGenerateFurMeshRejectsNonFinite(t *testing.T) {
	base := render3d.Mesh{Positions: []math3d.Vec3{{}}}
	cases := []sceneformat.FurDoc{
		{Version: 2, Count: 1, Length: float32(math.NaN()), Segments: 1},
		{Version: 2, Count: 1, Length: 1, LengthVariation: float32(math.Inf(1)), Segments: 1},
		{Version: 2, Count: 1, Length: 1, Droop: float32(math.NaN()), Segments: 1},
	}
	for i, fur := range cases {
		if _, err := GenerateFurMesh(base, fur); err == nil {
			t.Errorf("case %d: expected non-finite value error", i)
		}
	}
}
