package skeletal

import (
	"math"
	"testing"
)

func TestDeformMesh(t *testing.T) {
	m := MeshAttachment{Vertices: []float32{0, 0, 1, 0}, UVs: []float32{0, 0, 1, 0}, Triangles: []uint16{0, 1, 1}, Weights: [][]MeshWeight{{{Bone: "root", Weight: 1}}, {{Bone: "root", Weight: 1}}}}
	if err := m.Validate(map[string]bool{"root": true}); err != nil {
		t.Fatal(err)
	}
	v := DeformMesh(m, map[string]BoneTransform{"root": {X: 2, ScaleX: 1, ScaleY: 1}}, nil)
	if v[0] != 2 {
		t.Fatal(v)
	}
}

func TestDeformMeshCheckedRotatesAndBlends(t *testing.T) {
	m := MeshAttachment{
		Vertices: []float32{1, 0},
		UVs:      []float32{0, 0},
		Weights:  [][]MeshWeight{{{Bone: "a", Weight: .25}, {Bone: "b", Weight: .75}}},
	}
	v, err := DeformMeshChecked(m, map[string]BoneTransform{
		"a": {ScaleX: 1, ScaleY: 1},
		"b": {Rotation: math.Pi / 2, ScaleX: 1, ScaleY: 1},
	}, []float32{1, 2})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(float64(v[0]+1)) > 1e-5 || math.Abs(float64(v[1]-2)) > 1e-5 {
		t.Fatalf("blended rotation = %v", v)
	}
}

func TestDeformMeshCheckedRejectsInvalidInputs(t *testing.T) {
	m := MeshAttachment{Vertices: []float32{0, 0}, UVs: []float32{0, 0}, Weights: [][]MeshWeight{{{Bone: "root", Weight: 1}}}}
	for name, offsets := range map[string][]float32{
		"odd":      {1},
		"oversize": {0, 0, 0},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := DeformMeshChecked(m, map[string]BoneTransform{"root": {ScaleX: 1, ScaleY: 1}}, offsets); err == nil {
				t.Fatal("accepted invalid offsets")
			}
		})
	}
	if got := DeformMesh(m, nil, nil); got != nil {
		t.Fatalf("missing bone returned %v", got)
	}
}

func TestMeshAttachmentValidateRejectsNonFiniteVertices(t *testing.T) {
	nan := float32(math.NaN())
	for name, m := range map[string]MeshAttachment{
		"vertex": {Vertices: []float32{nan, 0}, UVs: []float32{0, 0}, Weights: [][]MeshWeight{{{Bone: "root", Weight: 1}}}},
		"uv":     {Vertices: []float32{0, 0}, UVs: []float32{0, float32(math.Inf(1))}, Weights: [][]MeshWeight{{{Bone: "root", Weight: 1}}}},
	} {
		if err := m.Validate(map[string]bool{"root": true}); err == nil {
			t.Errorf("%s: accepted a non-finite value", name)
		}
	}
}
