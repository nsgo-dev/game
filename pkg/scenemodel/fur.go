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
	if fur.Version != 2 || fur.Count < 1 || fur.Length <= 0 || fur.Segments < 1 || fur.LengthVariation < 0 || fur.LengthVariation > 1 || fur.RootWidth < 0 || !finite(fur.Length) || !finite(fur.LengthVariation) || !finite(fur.RootWidth) || !finite(fur.Droop) {
		return render3d.Mesh{}, fmt.Errorf("scenemodel: invalid fur settings")
	}
	if len(base.Positions) == 0 {
		return render3d.Mesh{}, fmt.Errorf("scenemodel: fur base mesh has no positions")
	}
	seg := fur.Segments
	if seg > 16 {
		seg = 16
	}
	out := render3d.Mesh{Positions: make([]math3d.Vec3, 0, fur.Count*(seg+1)*2), Normals: make([]math3d.Vec3, 0, fur.Count*(seg+1)*2), UVs: make([]math3d.Vec2, 0, fur.Count*(seg+1)*2), Indices: make([]uint32, 0, fur.Count*seg*6)}
	rng := rand.New(rand.NewSource(int64(fur.Seed)))
	for i := 0; i < fur.Count; i++ {
		rootIndex := rng.Intn(len(base.Positions))
		p := base.Positions[rootIndex]
		n := math3d.Vec3{X: 0, Y: 1, Z: 0}
		if len(base.Normals) == len(base.Positions) {
			n = base.Normals[rootIndex]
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
			half := width * (1 - t)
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

func unit(v math3d.Vec3) math3d.Vec3 {
	l := float32(math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z)))
	if l == 0 {
		return v
	}
	return v.Scale(1 / l)
}

func finite(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }
