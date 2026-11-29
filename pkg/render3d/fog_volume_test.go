package render3d_test

import (
	"errors"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"math"
	"testing"
)

func TestFogVolumeValidation(t *testing.T) {
	v := render3d.FogVolume{Shape: render3d.FogEllipsoid, Transform: math3d.Mat4Identity(), Density: .3, Color: [3]float32{.5, .6, .7}, HeightFalloff: .2, EdgeFade: .1, Anisotropy: .4}
	if err := v.Validate(); err != nil {
		t.Fatal(err)
	}
	v.Shape = 99
	if err := v.Validate(); !errors.Is(err, render3d.ErrInvalidFog) {
		t.Fatalf("shape error = %v, want ErrInvalidFog", err)
	}
	v.Shape = render3d.FogBox
	v.Density = float32(math.NaN())
	if err := v.Validate(); !errors.Is(err, render3d.ErrInvalidFog) {
		t.Fatalf("density error = %v, want ErrInvalidFog", err)
	}
	v.Density = .3
	v.Transform = math3d.Mat4{}
	if err := v.Validate(); !errors.Is(err, render3d.ErrInvalidFog) {
		t.Fatalf("singular transform error = %v, want ErrInvalidFog", err)
	}
	v.Transform = math3d.Scale(math3d.Vec3{X: 2, Y: 0, Z: 2})
	if err := v.Validate(); !errors.Is(err, render3d.ErrInvalidFog) {
		t.Fatalf("flattened transform error = %v, want ErrInvalidFog", err)
	}
}
