package scenemodel

import (
	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"math"
	"testing"
)

func TestGltfCameraDoc(t *testing.T) {
	gc := &gltf.Camera{Type: gltf.CameraPerspective, YFOV: math.Pi / 2, ZNear: .2, ZFar: 50}
	d := gltfCameraDoc(gc)
	if d.EffectiveProjection() != sceneformat.ProjectionPerspective || math.Abs(float64(d.EffectiveFOV()-90)) > .001 {
		t.Fatalf("perspective conversion: %+v", d)
	}
	gc = &gltf.Camera{Type: gltf.CameraOrthographic, YMag: 8, ZNear: .1, ZFar: 20}
	d = gltfCameraDoc(gc)
	if d.EffectiveProjection() != sceneformat.ProjectionOrthographic || d.EffectiveOrthoHeight() != 16 {
		t.Fatalf("orthographic conversion: %+v", d)
	}
}

func TestGltfCameraDocDefaultsInvalidValues(t *testing.T) {
	d := gltfCameraDoc(&gltf.Camera{Type: gltf.CameraPerspective})
	if d.Near != nil || d.Far != nil || d.FOV != nil {
		t.Fatalf("zero perspective values should use scene defaults: %+v", d)
	}
	d = gltfCameraDoc(&gltf.Camera{Type: gltf.CameraOrthographic})
	if d.Near != nil || d.Far != nil || d.OrthoHeight != nil {
		t.Fatalf("zero orthographic values should use scene defaults: %+v", d)
	}
}

func TestGltfCameraDocRejectsNonFiniteValues(t *testing.T) {
	for _, bad := range []float32{float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.NaN())} {
		d := gltfCameraDoc(&gltf.Camera{Type: gltf.CameraPerspective, YFOV: bad, ZNear: bad, ZFar: bad})
		if d.Near != nil || d.Far != nil || d.FOV != nil {
			t.Fatalf("non-finite perspective value %v should use scene defaults: %+v", bad, d)
		}
		d = gltfCameraDoc(&gltf.Camera{Type: gltf.CameraOrthographic, YMag: bad, ZNear: bad, ZFar: bad})
		if d.Near != nil || d.Far != nil || d.OrthoHeight != nil {
			t.Fatalf("non-finite orthographic value %v should use scene defaults: %+v", bad, d)
		}
	}
	d := gltfCameraDoc(&gltf.Camera{Type: gltf.CameraPerspective, YFOV: math.Pi / 4, ZNear: float32(math.NaN()), ZFar: 80})
	if d.Near != nil || d.Far == nil || d.FOV == nil {
		t.Fatalf("mixed perspective values should filter independently: %+v", d)
	}
	d = gltfCameraDoc(&gltf.Camera{Type: gltf.CameraOrthographic, YMag: 6, ZNear: .1, ZFar: float32(math.Inf(1))})
	if d.Near == nil || d.Far != nil || d.OrthoHeight == nil {
		t.Fatalf("mixed orthographic values should filter independently: %+v", d)
	}
}
