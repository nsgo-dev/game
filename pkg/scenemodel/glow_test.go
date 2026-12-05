package scenemodel_test

import (
	"testing"

	"github.com/nsgo-dev/game/pkg/quality"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

func TestEnvironmentGlowResolvesBloom(t *testing.T) {
	def := render3d.DefaultBloomConfig()
	all := def
	all.Intensity, all.Threshold, all.SoftKnee, all.Radius, all.HalfRes = 1.2, 2, 0.3, 4, false
	partial := def
	partial.Intensity = 1
	zeros := def
	zeros.Threshold, zeros.SoftKnee, zeros.Radius = 0, 0, 0
	off := def
	off.Intensity = 0
	for _, tc := range []struct {
		name     string
		env      string
		want     render3d.BloomConfig
		hasBloom bool
	}{
		{"no glow", "environment: {tonemapping: aces}", render3d.BloomConfig{}, false},
		{"empty glow keeps every default", "environment: {glow: {}}", def, true},
		{"every field set", "environment: {glow: {intensity: 1.2, threshold: 2, softKnee: 0.3, radius: 4, halfRes: false}}", all, true},
		{"omitted fields keep defaults", "environment: {glow: {intensity: 1}}", partial, true},
		{"explicit zeros are kept", "environment: {glow: {threshold: 0, softKnee: 0, radius: 0}}", zeros, true},
		{"zero intensity disables glow", "environment: {glow: {intensity: 0}}", off, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := sceneformat.Parse([]byte("version: 4\n" + tc.env + "\nlayers: [{name: world}]\n"))
			if err != nil {
				t.Fatal(err)
			}
			built, err := scenemodel.Build(doc, scene3d.NewScene().Root(), nil)
			if err != nil {
				t.Fatal(err)
			}
			env := built.Environment
			if env.Bloom != tc.want || env.HasBloom != tc.hasBloom {
				t.Fatalf("Bloom = %+v, HasBloom = %v; want %+v, %v", env.Bloom, env.HasBloom, tc.want, tc.hasBloom)
			}
			if env.Bloom.BlurPasses != tc.want.BlurPasses {
				t.Fatalf("BlurPasses = %d, want %d", env.Bloom.BlurPasses, tc.want.BlurPasses)
			}
		})
	}
}

func TestEnvironmentGlowForQuality(t *testing.T) {
	doc, err := sceneformat.Parse([]byte("version: 4\nenvironment: {glow: {intensity: 1}}\nlayers: [{name: world}]\n"))
	if err != nil {
		t.Fatal(err)
	}
	built, err := scenemodel.Build(doc, scene3d.NewScene().Root(), nil)
	if err != nil {
		t.Fatal(err)
	}
	env := built.Environment
	if low := env.ForQuality(quality.DefaultPreset(quality.Low)); low.HasBloom {
		t.Fatal("Low quality preset kept bloom on")
	}
	if high := env.ForQuality(quality.DefaultPreset(quality.High)); !high.HasBloom || high.Bloom != env.Bloom {
		t.Fatalf("High quality preset changed bloom: %+v", high.Bloom)
	}
	allow := true
	low := quality.DefaultPreset(quality.Low)
	low.Bloom = &allow
	if !env.ForQuality(low).HasBloom {
		t.Fatal("Low preset with bloom: true turned bloom off")
	}
}
