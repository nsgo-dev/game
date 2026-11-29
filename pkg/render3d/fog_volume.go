package render3d

import (
	"fmt"

	"github.com/nsgo-dev/game/pkg/math3d"
)

// FogVolumeShape selects the analytic local fog volume primitive.
type FogVolumeShape uint8

const (
	FogBox FogVolumeShape = iota
	FogEllipsoid
	FogCylinder
)

// FogVolume is an analytic local fog region composited over opaque scene depth.
type FogVolume struct {
	Shape         FogVolumeShape
	Transform     math3d.Mat4
	Density       float32
	Color         [3]float32
	Emission      [3]float32
	HeightFalloff float32
	EdgeFade      float32
	Anisotropy    float32
}

// Validate checks the shape, the density, the finite color, emission and controls, and that the transform is finite and invertible.
func (v FogVolume) Validate() error {
	if v.Shape > FogCylinder {
		return fmt.Errorf("%w: invalid fog volume shape %d", ErrInvalidFog, v.Shape)
	}
	if !finite(v.Density) || v.Density < 0 {
		return fmt.Errorf("%w: fog volume density must be finite and non-negative", ErrInvalidFog)
	}
	if !finite(v.HeightFalloff) || v.HeightFalloff < 0 || !finite(v.EdgeFade) || v.EdgeFade < 0 || !finite(v.Anisotropy) || v.Anisotropy < -1 || v.Anisotropy > 1 {
		return fmt.Errorf("%w: invalid fog volume controls", ErrInvalidFog)
	}
	for _, c := range v.Color {
		if !finite(c) || c < 0 {
			return fmt.Errorf("%w: fog volume color must be finite and non-negative", ErrInvalidFog)
		}
	}
	for _, c := range v.Emission {
		if !finite(c) || c < 0 {
			return fmt.Errorf("%w: fog volume emission must be finite and non-negative", ErrInvalidFog)
		}
	}
	for _, m := range v.Transform {
		if !finite(m) {
			return fmt.Errorf("%w: fog volume transform must be finite", ErrInvalidFog)
		}
	}
	// A pass intersects the view ray with the shape in its local space, so the transform has to be invertible.
	if _, ok := v.Transform.Inverse(); !ok {
		return fmt.Errorf("%w: fog volume transform is not invertible", ErrInvalidFog)
	}
	return nil
}
