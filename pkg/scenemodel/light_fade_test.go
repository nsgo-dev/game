package scenemodel

import (
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
)

func TestLightFade(t *testing.T) {
	cases := []struct {
		name            string
		f               sceneformat.FadeSettings
		d, wantL, wantS float32
	}{
		{"off", sceneformat.FadeSettings{}, 10, 1, 1},
		{"before", sceneformat.FadeSettings{Begin: 8, Length: 4}, 4, 1, 1},
		{"mid", sceneformat.FadeSettings{Begin: 8, Length: 4}, 10, .5, .25},
		{"after", sceneformat.FadeSettings{Begin: 8, Length: 4}, 13, 0, 0},
		{"hard", sceneformat.FadeSettings{Begin: 8}, 8, 0, 0},
		{"hard_before", sceneformat.FadeSettings{Begin: 8}, 7.9, 1, 1},
		{"shadow", sceneformat.FadeSettings{Begin: 8, Length: 4, Shadow: 12}, 10, .5, .5},
		{"shadow_before_light", sceneformat.FadeSettings{Begin: 20, Length: 4, Shadow: 5}, 7, 1, .5},
		{"shadow_only_near", sceneformat.FadeSettings{Shadow: 5}, 4, 1, 1},
		{"shadow_only_far", sceneformat.FadeSettings{Shadow: 5}, 6, 1, 0},
		{"begin_zero_length", sceneformat.FadeSettings{Length: 4}, 2, .5, .25},
		{"negative_distance", sceneformat.FadeSettings{Begin: 8, Length: 4}, -3, 1, 1},
	}
	for _, tc := range cases {
		l, s := LightFade(tc.f, tc.d)
		if math.Abs(float64(l-tc.wantL)) > 1e-5 || math.Abs(float64(s-tc.wantS)) > 1e-5 {
			t.Errorf("%s: LightFade = %v, %v, want %v, %v", tc.name, l, s, tc.wantL, tc.wantS)
		}
		if s > l+1e-6 {
			t.Errorf("%s: shadow factor %v above light factor %v", tc.name, s, l)
		}
	}
}

// fadeRowDoc is the FadeRow scene from issue #3234 with a second spot caster: the camera sits at (0, 2, 6), lamp-near is about 4 m away, lamp-mid about 10 m (half faded) and lamp-far about 18 m (faded out). spot-a's shadow fades out from 5 m to 9 m while its light stays on until 20 m, so at the camera only spot-b casts a spot shadow.
func fadeRowDoc() *sceneformat.SceneDoc {
	fade := sceneformat.FadeSettings{Begin: 8, Length: 4}
	lamp := func(id string, z float32) sceneformat.ObjectDoc {
		return sceneformat.ObjectDoc{ID: id, Y: 1, PosZ: z, Light: &sceneformat.LightDoc{
			Kind: sceneformat.LightPoint, Color: "#ffcc88", Intensity: sceneformat.Float32(4), Range: 6, Fade: fade,
		}}
	}
	spot := func(id string, x float32, f sceneformat.FadeSettings) sceneformat.ObjectDoc {
		return sceneformat.ObjectDoc{ID: id, X: x, Y: 4, PosZ: -6, RotX: -1.5708, Light: &sceneformat.LightDoc{
			Kind: sceneformat.LightSpot, Intensity: sceneformat.Float32(6), Range: 10, OuterCone: sceneformat.Float32(40), Shadows: true, Fade: f,
		}}
	}
	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "FadeRow",
		Layers: []sceneformat.LayerDoc{{
			Name: "level",
			Objects: []sceneformat.ObjectDoc{
				{ID: "cam", Y: 2, PosZ: 6, Camera: &sceneformat.Camera3DDoc{FOV: sceneformat.Float32(60), Current: true}},
				lamp("lamp-near", 2),
				lamp("lamp-mid", -4),
				lamp("lamp-far", -12),
				{ID: "lamp-plain", Y: 1, PosZ: -40, Light: &sceneformat.LightDoc{Kind: sceneformat.LightPoint, Intensity: sceneformat.Float32(3), Range: 6}},
				spot("spot-a", 0, sceneformat.FadeSettings{Begin: 20, Length: 4, Shadow: 5}),
				spot("spot-b", 3, sceneformat.FadeSettings{}),
			},
		}},
	}
}

func buildFadeRow(t *testing.T) *Built {
	t.Helper()
	b, err := Build(fadeRowDoc(), scene3d.NewNode("root"), nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return b
}

func pointIntensities(points []render3d.PointLight) map[float32]float32 {
	m := make(map[float32]float32, len(points))
	for _, p := range points {
		m[p.Position.Z] = p.Intensity
	}
	return m
}

func TestLightRigAppliesFade(t *testing.T) {
	b := buildFadeRow(t)
	camPos := math3d.Vec3{Y: 2, Z: 6}
	midWant, _ := LightFade(sceneformat.FadeSettings{Begin: 8, Length: 4}, math3d.Vec3{Y: 1, Z: -4}.Sub(camPos).Len())
	midWant *= 4

	got := pointIntensities(b.LightRig().Point)
	if len(got) != 3 {
		t.Fatalf("LightRig points = %v, want lamp-near, lamp-mid and lamp-plain", got)
	}
	if got[2] != 4 {
		t.Errorf("lamp-near intensity = %v, want 4", got[2])
	}
	if math.Abs(float64(got[-4]-midWant)) > 1e-5 || got[-4] < 1.6 || got[-4] > 2.4 {
		t.Errorf("lamp-mid intensity = %v, want about half of 4 (%v)", got[-4], midWant)
	}
	if _, ok := got[-12]; ok {
		t.Errorf("lamp-far is in the rig after fading out")
	}
	if v, ok := got[-40]; !ok || v != 3 {
		t.Errorf("lamp-plain without fade = %v, %v, want kept at intensity 3", v, ok)
	}

	rig, local := b.SceneLights()
	if len(rig.Point) != 0 {
		t.Errorf("SceneLights rig points = %d, want 0 (no point caster)", len(rig.Point))
	}
	var clusterPoints []render3d.PointLight
	for _, cl := range local {
		if cl.Kind == render3d.ClusterLightPoint {
			clusterPoints = append(clusterPoints, render3d.PointLight{Position: cl.Position, Intensity: cl.Intensity})
		}
	}
	gotLocal := pointIntensities(clusterPoints)
	if len(gotLocal) != 3 || gotLocal[2] != 4 || math.Abs(float64(gotLocal[-4]-midWant)) > 1e-5 {
		t.Errorf("SceneLights cluster points = %v, want lamp-near 4, lamp-mid %v and lamp-plain", gotLocal, midWant)
	}
	if _, ok := gotLocal[-12]; ok {
		t.Errorf("lamp-far is in the cluster list after fading out")
	}
}

func TestShadowCasterFollowsShadowFade(t *testing.T) {
	b := buildFadeRow(t)
	_, _, spot := b.ShadowLights()
	if spot == nil || spot.Position.X != 3 {
		t.Fatalf("ShadowLights spot = %+v, want spot-b at x = 3 after spot-a's shadow faded out", spot)
	}
	if rig := b.LightRig(); len(rig.Spot) != 2 || rig.Spot[0].Position.X != 3 {
		t.Fatalf("LightRig spot slot 0 = %+v, want spot-b", rig.Spot)
	}
	rig, local := b.SceneLights()
	if len(rig.Spot) != 1 || rig.Spot[0].Position.X != 3 {
		t.Fatalf("SceneLights spot slot 0 = %+v, want spot-b", rig.Spot)
	}
	var spotA bool
	for _, cl := range local {
		if cl.Kind == render3d.ClusterLightSpot && cl.Position.X == 0 && cl.Intensity == 6 {
			spotA = true
		}
	}
	if !spotA {
		t.Errorf("spot-a is not lit through the cluster list after losing its shadow slot")
	}

	// From a camera next to spot-a, its shadow is back and it takes slot 0 again; PrepareScene passes this position.
	near := math3d.Vec3{X: 0, Y: 4, Z: -3}
	_, _, spot, _ = b.shadowLights(near)
	if spot == nil || spot.Position.X != 0 {
		t.Fatalf("shadowLights(near) spot = %+v, want spot-a", spot)
	}
	rig, _, err := b.appendSceneLightsFiltered(nil, nil, false, near)
	if err != nil {
		t.Fatalf("appendSceneLightsFiltered: %v", err)
	}
	if len(rig.Spot) != 1 || rig.Spot[0].Position.X != 0 {
		t.Fatalf("appendSceneLightsFiltered(near) spot slot 0 = %+v, want spot-a", rig.Spot)
	}
	if rig := b.LightRigNear(near); len(rig.Spot) != 2 || rig.Spot[0].Position.X != 0 {
		t.Fatalf("LightRigNear(near) spot slot 0 = %+v, want spot-a", rig.Spot)
	}
}
