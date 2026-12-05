package scenemodel

import (
	"fmt"
	"math"
	"math/rand"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
)

// GenerateFurMesh creates deterministic ribbon strands rooted on base. It is
// intended for static fur authored in a scene's Fur component.
func GenerateFurMesh(base render3d.Mesh, fur sceneformat.FurDoc) (render3d.Mesh, error) {
	if fur.Version != 2 || fur.Count < 1 || fur.Count > 200000 || fur.Length <= 0 || fur.Segments < 1 {
		return render3d.Mesh{}, fmt.Errorf("scenemodel: invalid fur settings")
	}
	// Reject non-finite values before they reach mesh vertices; NaNs would make
	// validation and GPU uploads nondeterministic. Keep authored ranges aligned
	// with FurDoc's schema even when this helper is called directly.
	if !finite(fur.Length, fur.LengthVariation, fur.RootWidth, fur.TipWidth, fur.Droop, fur.NormalJitter) ||
		fur.LengthVariation < 0 || fur.LengthVariation > 1 || fur.RootWidth < 0 || fur.TipWidth < 0 ||
		fur.Droop < 0 || fur.Droop > 1 || fur.NormalJitter < 0 || fur.NormalJitter > 1 {
		return render3d.Mesh{}, fmt.Errorf("scenemodel: invalid fur settings")
	}
	for _, p := range base.Positions {
		if !finite(p.X, p.Y, p.Z) {
			return render3d.Mesh{}, fmt.Errorf("scenemodel: fur base mesh has non-finite position")
		}
	}
	for _, n := range base.Normals {
		if !finite(n.X, n.Y, n.Z) {
			return render3d.Mesh{}, fmt.Errorf("scenemodel: fur base mesh has non-finite normal")
		}
	}
	if len(base.Positions) == 0 {
		return render3d.Mesh{}, fmt.Errorf("scenemodel: fur base mesh has no positions")
	}
	if len(base.Indices)%3 != 0 {
		return render3d.Mesh{}, fmt.Errorf("scenemodel: fur base mesh indices are not triangles")
	}
	if len(base.Indices) == 0 && len(base.Positions)%3 != 0 {
		return render3d.Mesh{}, fmt.Errorf("scenemodel: fur base mesh positions are not triangles")
	}
	for _, idx := range base.Indices {
		if uint64(idx) >= uint64(len(base.Positions)) {
			return render3d.Mesh{}, fmt.Errorf("scenemodel: fur base mesh index %d out of range", idx)
		}
	}
	seg := fur.Segments
	if seg > 16 {
		seg = 16
	}
	out := render3d.Mesh{Positions: make([]math3d.Vec3, 0, fur.Count*(seg+1)*2), Normals: make([]math3d.Vec3, 0, fur.Count*(seg+1)*2), UVs: make([]math3d.Vec2, 0, fur.Count*(seg+1)*2), Indices: make([]uint32, 0, fur.Count*seg*6)}
	rng := rand.New(rand.NewSource(int64(fur.Seed)))
	for i := 0; i < fur.Count; i++ {
		// Sample triangle area and barycentric coordinates for uniform surface coverage.
		triCount := len(base.Positions) / 3
		if len(base.Indices) >= 3 {
			triCount = len(base.Indices) / 3
		}
		tri := rng.Intn(maxInt(1, triCount))
		var ia, ib, ic int
		if len(base.Positions) < 3 {
			ia = rng.Intn(len(base.Positions))
			ib, ic = ia, ia
		} else {
			if len(base.Indices) >= 3 {
				ia, ib, ic = int(base.Indices[tri*3]), int(base.Indices[tri*3+1]), int(base.Indices[tri*3+2])
			} else {
				ia, ib, ic = tri*3, tri*3+1, tri*3+2
			}
		}
		u, v := rng.Float32(), rng.Float32()
		if u+v > 1 {
			u, v = 1-u, 1-v
		}
		w := 1 - u - v
		p := base.Positions[ia].Scale(w).Add(base.Positions[ib].Scale(u)).Add(base.Positions[ic].Scale(v))
		n := math3d.Vec3{X: 0, Y: 1, Z: 0}
		if len(base.Normals) == len(base.Positions) {
			n = base.Normals[ia].Scale(w).Add(base.Normals[ib].Scale(u)).Add(base.Normals[ic].Scale(v))
		} else {
			n = base.Positions[ib].Sub(base.Positions[ia]).Cross(base.Positions[ic].Sub(base.Positions[ia]))
		}
		if n.Len() == 0 {
			n = math3d.Vec3{Y: 1}
		}
		n = unit(n)
		tangent := math3d.Vec3{X: n.Z, Y: 0, Z: -n.X}
		if tangent.Len() == 0 {
			tangent = math3d.Vec3{X: 1}
		}
		tangent = unit(tangent)
		width := fur.RootWidth
		if width == 0 {
			width = .01
		}
		l := fur.Length * (1 - fur.LengthVariation/2 + fur.LengthVariation*rng.Float32())
		baseIdx := uint32(len(out.Positions))
		for s := 0; s <= seg; s++ {
			t := float32(s) / float32(seg)
			center := p.Add(n.Scale(l * t))
			center.Y -= fur.Droop * l * t * t
			half := (width*(1-t) + fur.TipWidth*t)
			a := center.Sub(tangent.Scale(half))
			b := center.Add(tangent.Scale(half))
			out.Positions = append(out.Positions, a, b)
			out.Normals = append(out.Normals, n, n)
			out.UVs = append(out.UVs, math3d.Vec2{Y: t}, math3d.Vec2{X: 1, Y: t})
		}
		for s := 0; s < seg; s++ {
			j := baseIdx + uint32(s*2)
			out.Indices = append(out.Indices, j, j+1, j+2, j+1, j+3, j+2)
		}
	}
	return out, nil
}

func finite(vs ...float32) bool {
	for _, v := range vs {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return false
		}
	}
	return true
}

func unit(v math3d.Vec3) math3d.Vec3 {
	l := float32(math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z)))
	if l == 0 {
		return v
	}
	return v.Scale(1 / l)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
