package skeletal

import (
	"fmt"
	"math"
)

// MeshAttachment is a CPU-deformed weighted triangle mesh in attachment space.
type MeshAttachment struct {
	Frame     string
	UVs       []float32
	Vertices  []float32
	Triangles []uint16
	Weights   [][]MeshWeight
}

// MeshWeight is how strongly one bone moves a mesh vertex.
type MeshWeight struct {
	Bone   string
	Weight float32
}

// Validate reports an error unless the mesh has one UV per vertex, finite vertex and UV values, whole triangles indexing existing vertices, and for each vertex one to four finite, non-negative weights on bones in bones that sum to 1.
func (m MeshAttachment) Validate(bones map[string]bool) error {
	if err := m.validateGeometry(); err != nil {
		return err
	}
	for _, ws := range m.Weights {
		if len(ws) == 0 || len(ws) > 4 {
			return fmt.Errorf("skeletal: mesh vertices need one to four weights")
		}
		var sum float32
		for _, w := range ws {
			if !bones[w.Bone] || !finite(w.Weight) || w.Weight < 0 {
				return fmt.Errorf("skeletal: invalid mesh weight %q", w.Bone)
			}
			sum += w.Weight
		}
		if sum < .999 || sum > 1.001 {
			return fmt.Errorf("skeletal: mesh weights must sum to 1")
		}
	}
	return nil
}

func (m MeshAttachment) validateGeometry() error {
	if len(m.Vertices)%2 != 0 || len(m.UVs) != len(m.Vertices) {
		return fmt.Errorf("skeletal: mesh vertices and uvs must have equal x/y pairs")
	}
	for i := range m.Vertices {
		if !finite(m.Vertices[i]) || !finite(m.UVs[i]) {
			return fmt.Errorf("skeletal: mesh vertex or uv value %d is not finite", i)
		}
	}
	if len(m.Triangles)%3 != 0 {
		return fmt.Errorf("skeletal: mesh triangles must be groups of three")
	}
	for _, i := range m.Triangles {
		if int(i) >= len(m.Vertices)/2 {
			return fmt.Errorf("skeletal: mesh triangle index %d out of range", i)
		}
	}
	if len(m.Weights) != len(m.Vertices)/2 {
		return fmt.Errorf("skeletal: mesh weights must match vertices")
	}
	return nil
}

// ValidateDeformOffsets checks optional per-vertex offsets before deformation.
// Offsets must contain one x/y pair per vertex or be empty. A partial or
// oversized offset slice is rejected rather than silently producing a partial
// deformation.
func (m MeshAttachment) ValidateDeformOffsets(offsets []float32) error {
	if len(offsets) != 0 && len(offsets) != len(m.Vertices) {
		return fmt.Errorf("skeletal: mesh deform offsets must contain one x/y pair per vertex")
	}
	return nil
}

// DeformMeshChecked applies linear blend skinning from local vertex positions
// and bone transforms. It validates the attachment, every referenced bone and
// optional deform offsets before allocating the output.
func DeformMeshChecked(m MeshAttachment, bones map[string]BoneTransform, offsets []float32) ([]float32, error) {
	if err := m.ValidateDeformOffsets(offsets); err != nil {
		return nil, err
	}
	known := make(map[string]bool, len(bones))
	for name := range bones {
		known[name] = true
	}
	if err := m.Validate(known); err != nil {
		return nil, err
	}
	for name := range bones {
		if !finite(bones[name].X) || !finite(bones[name].Y) || !finite(bones[name].Rotation) || !finite(bones[name].ScaleX) || !finite(bones[name].ScaleY) {
			return nil, fmt.Errorf("skeletal: non-finite bone transform %q", name)
		}
	}
	for i, ws := range m.Weights {
		for _, w := range ws {
			if _, ok := bones[w.Bone]; !ok {
				return nil, fmt.Errorf("skeletal: missing mesh bone %q for vertex %d", w.Bone, i)
			}
		}
	}
	return deformMesh(m, bones, offsets), nil
}

// DeformMesh applies linear blend skinning from local vertex positions and
// bone transforms. Invalid input returns nil. Call DeformMeshChecked when the
// caller needs the validation error.
func DeformMesh(m MeshAttachment, bones map[string]BoneTransform, offsets []float32) []float32 {
	out, err := DeformMeshChecked(m, bones, offsets)
	if err != nil {
		return nil
	}
	return out
}

// DeformMeshInto writes skinned positions into dst and returns the written
// prefix. dst must have room for len(m.Vertices) values. It avoids per-frame
// allocation for callers that retain a mesh scratch buffer.
func DeformMeshInto(dst []float32, m MeshAttachment, bones map[string]BoneTransform, offsets []float32) ([]float32, error) {
	if len(dst) < len(m.Vertices) {
		return nil, fmt.Errorf("skeletal: destination is too small for mesh vertices")
	}
	if err := m.ValidateDeformOffsets(offsets); err != nil {
		return nil, err
	}
	known := make(map[string]bool, len(bones))
	for name := range bones {
		known[name] = true
	}
	if err := m.Validate(known); err != nil {
		return nil, err
	}
	for name, b := range bones {
		if !finite(b.X) || !finite(b.Y) || !finite(b.Rotation) || !finite(b.ScaleX) || !finite(b.ScaleY) {
			return nil, fmt.Errorf("skeletal: non-finite bone transform %q", name)
		}
	}
	clear(dst[:len(m.Vertices)])
	for i := 0; i < len(m.Vertices)/2; i++ {
		x, y := m.Vertices[2*i], m.Vertices[2*i+1]
		if len(offsets) != 0 {
			x += offsets[2*i]
			y += offsets[2*i+1]
		}
		for _, w := range m.Weights[i] {
			b := bones[w.Bone]
			c, s := float32(math.Cos(float64(b.Rotation))), float32(math.Sin(float64(b.Rotation)))
			dst[2*i] += w.Weight * (b.X + x*b.ScaleX*c - y*b.ScaleY*s)
			dst[2*i+1] += w.Weight * (b.Y + x*b.ScaleX*s + y*b.ScaleY*c)
		}
	}
	return dst[:len(m.Vertices)], nil
}

func deformMesh(m MeshAttachment, bones map[string]BoneTransform, offsets []float32) []float32 {
	out := make([]float32, len(m.Vertices))
	for i := 0; i < len(m.Vertices)/2; i++ {
		x, y := m.Vertices[2*i], m.Vertices[2*i+1]
		if len(offsets) != 0 {
			x += offsets[2*i]
			y += offsets[2*i+1]
		}
		for _, w := range m.Weights[i] {
			b := bones[w.Bone]
			c, s := float32(math.Cos(float64(b.Rotation))), float32(math.Sin(float64(b.Rotation)))
			out[2*i] += w.Weight * (b.X + x*b.ScaleX*c - y*b.ScaleY*s)
			out[2*i+1] += w.Weight * (b.Y + x*b.ScaleX*s + y*b.ScaleY*c)
		}
	}
	return out
}

func finite(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }
