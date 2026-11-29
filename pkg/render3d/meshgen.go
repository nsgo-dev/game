package render3d

import (
	"fmt"
	"github.com/nsgo-dev/game/pkg/math3d"
	"math"
)

// GenerateNormals replaces m.Normals with normals computed from triangle winding (counter-clockwise front faces).
//
// With smooth set, each vertex gets the area-weighted average of the faces that share it. Without it, each vertex gets the normal of the last triangle that uses it, so flat shading needs vertices that are not shared between faces (a non-indexed mesh, or one indexed without sharing). The angle argument is accepted for a future crease threshold and is not used: smoothing does not split vertices. A degenerate triangle contributes a zero normal.
func (m *Mesh) GenerateNormals(smooth bool, _ float32) error {
	if m == nil {
		return fmt.Errorf("%w: nil mesh", ErrInvalidMesh)
	}
	if err := m.Validate(); err != nil {
		return err
	}
	m.Normals = make([]math3d.Vec3, len(m.Positions))
	m.eachTriangle(func(a, b, c uint32) {
		p0, p1, p2 := m.Positions[a], m.Positions[b], m.Positions[c]
		n := p1.Sub(p0).Cross(p2.Sub(p0))
		if smooth {
			m.Normals[a] = m.Normals[a].Add(n)
			m.Normals[b] = m.Normals[b].Add(n)
			m.Normals[c] = m.Normals[c].Add(n)
		} else {
			n = n.Norm()
			m.Normals[a] = n
			m.Normals[b] = n
			m.Normals[c] = n
		}
	})
	if smooth {
		for i := range m.Normals {
			m.Normals[i] = m.Normals[i].Norm()
		}
	}
	return nil
}

// GenerateTangents replaces m.Tangents with a tangent frame built from positions, normals and UVs, so a tangent-space normal map can be applied.
//
// Each tangent's XYZ points along increasing U, accumulated over the triangles sharing the vertex and made orthogonal to the vertex normal; W is +1 or -1, the handedness, so the bitangent is cross(normal, tangent) * W. A vertex whose triangles have degenerate UVs gets an arbitrary tangent orthogonal to its normal with W = +1. Smooth normals are generated first when m has none. Tangents require one UV per position.
func (m *Mesh) GenerateTangents() error {
	if m == nil {
		return fmt.Errorf("%w: nil mesh", ErrInvalidMesh)
	}
	if err := m.Validate(); err != nil {
		return err
	}
	if len(m.UVs) != len(m.Positions) {
		return fmt.Errorf("%w: tangents require one UV per position", ErrInvalidMesh)
	}
	if len(m.Normals) != len(m.Positions) {
		if err := m.GenerateNormals(true, 0); err != nil {
			return err
		}
	}
	tan := make([]math3d.Vec3, len(m.Positions))
	bit := make([]math3d.Vec3, len(m.Positions))
	m.eachTriangle(func(a, b, c uint32) {
		e1, e2 := m.Positions[b].Sub(m.Positions[a]), m.Positions[c].Sub(m.Positions[a])
		du1, dv1 := m.UVs[b].X-m.UVs[a].X, m.UVs[b].Y-m.UVs[a].Y
		du2, dv2 := m.UVs[c].X-m.UVs[a].X, m.UVs[c].Y-m.UVs[a].Y
		det := du1*dv2 - du2*dv1
		if det == 0 || !finite(det) {
			return
		}
		r := 1 / det
		t := e1.Scale(dv2 * r).Sub(e2.Scale(dv1 * r))
		bt := e2.Scale(du1 * r).Sub(e1.Scale(du2 * r))
		if !finite3(t) || !finite3(bt) {
			return
		}
		for _, i := range [3]uint32{a, b, c} {
			tan[i] = tan[i].Add(t)
			bit[i] = bit[i].Add(bt)
		}
	})
	m.Tangents = make([]math3d.Vec4, len(m.Positions))
	for i, n := range m.Normals {
		t := tan[i].Sub(n.Scale(n.Dot(tan[i]))).Norm()
		w := float32(1)
		if t == (math3d.Vec3{}) {
			t = math3d.Vec3Right()
			if float32(math.Abs(float64(n.Dot(t)))) > .9 {
				t = math3d.Vec3Up()
			}
			t = t.Sub(n.Scale(n.Dot(t))).Norm()
		} else if n.Cross(t).Dot(bit[i]) < 0 {
			w = -1
		}
		m.Tangents[i] = math3d.Vec4{X: t.X, Y: t.Y, Z: t.Z, W: w}
	}
	return nil
}

// eachTriangle calls fn with the vertex indices of every triangle of a validated mesh.
func (m *Mesh) eachTriangle(fn func(a, b, c uint32)) {
	if len(m.Indices) > 0 {
		for i := 0; i+2 < len(m.Indices); i += 3 {
			fn(m.Indices[i], m.Indices[i+1], m.Indices[i+2])
		}
		return
	}
	for i := 0; i+2 < len(m.Positions); i += 3 {
		fn(uint32(i), uint32(i+1), uint32(i+2))
	}
}
