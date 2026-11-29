package render3d_test

import (
	"github.com/nsgo-dev/game/pkg/render3d"
	"math"
	"testing"
)

func TestMaterialFeaturesValidation(t *testing.T) {
	var f render3d.MaterialFeatures
	if f.Enabled() {
		t.Fatal("zero features enabled")
	}
	f.Rim = &render3d.RimFeature{Amount: .4, Tint: .7}
	f.DistanceFade = &render3d.DistanceFadeFeature{Mode: render3d.DistanceFadeDither, Min: 2, Max: 20}
	f.Stencil = &render3d.StencilFeature{Mode: render3d.StencilOutline, Color: [4]float32{0, 0, 0, 1}, Thickness: .02}
	if !f.Enabled() {
		t.Fatal("features not enabled")
	}
	if err := f.Validate(); err != nil {
		t.Fatal(err)
	}
	f.Height = &render3d.HeightFeature{Scale: 1, MinLayers: 16, MaxLayers: 8}
	if err := f.Validate(); err == nil {
		t.Fatal("expected invalid layer range")
	}
	f.Height = nil
	f.ProximityFade = &render3d.ProximityFadeFeature{Distance: float32(math.NaN())}
	if err := f.Validate(); err == nil {
		t.Fatal("expected non-finite proximity distance")
	}
	f.ProximityFade = nil
	f.Rim = &render3d.RimFeature{Amount: float32(math.NaN()), Tint: .5}
	if err := f.Validate(); err == nil {
		t.Fatal("expected non-finite rim amount")
	}
	f.Rim = &render3d.RimFeature{Amount: .5, Tint: float32(math.NaN())}
	if err := f.Validate(); err == nil {
		t.Fatal("expected non-finite rim tint")
	}
}

func TestMaterialFeaturesAreValidatedByMaterial(t *testing.T) {
	m := render3d.DefaultMaterial()
	m.Features.Rim = &render3d.RimFeature{Amount: 2}
	if err := m.Validate(); err == nil {
		t.Fatal("expected invalid feature to fail material validation")
	}
}
