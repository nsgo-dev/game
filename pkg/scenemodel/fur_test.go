package scenemodel

import (
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
)

func TestGenerateFurMeshDeterministic(t *testing.T) {
	base := render3d.Mesh{Positions: []math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}}, Normals: []math3d.Vec3{{X: 0, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 0}}}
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

func TestGenerateFurMeshRejectsMalformedBaseAndCount(t *testing.T) {
	base := render3d.Mesh{Positions: []math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}}, Indices: []uint32{0, 1, 3}}
	if _, err := GenerateFurMesh(base, sceneformat.FurDoc{Version: 2, Count: 1, Length: 1, Segments: 1}); err == nil {
		t.Fatal("expected out-of-range index error")
	}
	if _, err := GenerateFurMesh(render3d.Mesh{Positions: base.Positions}, sceneformat.FurDoc{Version: 2, Count: 200001, Length: 1, Segments: 1}); err == nil {
		t.Fatal("expected count limit error")
	}
}

func TestGenerateFurMeshRejectsUnindexedRemainder(t *testing.T) {
	base := render3d.Mesh{Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}, {Z: 1}}}
	if _, err := GenerateFurMesh(base, sceneformat.FurDoc{Version: 2, Count: 1, Length: 1, Segments: 1}); err == nil {
		t.Fatal("expected unindexed remainder error")
	}
}

func TestGenerateFurMeshRejectsNonFiniteBase(t *testing.T) {
	base := render3d.Mesh{Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}}}
	base.Positions[1].X = float32(math.NaN())
	if _, err := GenerateFurMesh(base, sceneformat.FurDoc{Version: 2, Count: 1, Length: 1, Segments: 1}); err == nil {
		t.Fatal("expected non-finite position error")
	}
	base.Positions[1].X = 1
	base.Normals = []math3d.Vec3{{Y: 1}, {Y: 1}, {Z: float32(math.NaN())}}
	if _, err := GenerateFurMesh(base, sceneformat.FurDoc{Version: 2, Count: 1, Length: 1, Segments: 1}); err == nil {
		t.Fatal("expected non-finite normal error")
	}
}
