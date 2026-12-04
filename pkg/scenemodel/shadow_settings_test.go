package scenemodel

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
)

// shadowSettingsScene is a 200 m ground, a 1 m cube floating above its center, and a downward directional sun plus a shadowed spot and point light; SUN_SHADOW, SPOT_SHADOW and POINT_SHADOW are replaced with each light's shadow block.
const shadowSettingsScene = `version: 4
name: shadow_settings
environment:
  ambientColor: "#141414"
  ambientIntensity: 1
layers:
  - name: world
    objects:
      - id: sun
        rotX: -1.5707963
        light:
          kind: directional
          intensity: 3.5
          shadows: trueSUN_SHADOW
      - id: lamp
        y: 6
        rotX: -1.5707963
        light:
          kind: spot
          intensity: 0.1
          range: 20
          shadows: trueSPOT_SHADOW
      - id: bulb
        x: 30
        y: 4
        light:
          kind: point
          intensity: 0.1
          range: 10
          shadows: truePOINT_SHADOW
      - id: ground
        mesh: box
        y: -0.25
        scaleX: 200
        scaleY: 0.5
        scaleZ: 200
      - id: cube
        mesh: box
        y: 2
`

func newShadowSettingsRenderer(t *testing.T, sun, spot, point string, opts RendererOptions) (*Renderer, *gpu.SoftwareRenderer) {
	t.Helper()
	src := strings.NewReplacer("SUN_SHADOW", sun, "SPOT_SHADOW", spot, "POINT_SHADOW", point).Replace(shadowSettingsScene)
	doc, err := sceneformat.Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	built, err := Build(doc, scene3d.NewNode("root"), nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	sr := gpu.NewSoftwareRenderer(64, 64, gpu.FormatDepth24Plus)
	t.Cleanup(func() { sr.Close() })
	r, err := NewRenderer(nil, sr.Device(), built, opts)
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return r, sr
}

// shadowTestCamera looks straight down at the cube from 6 m above the ground, below the spot light, so the cube's shadow on the ground fills the middle of the image.
func shadowTestCamera() *scene3d.Camera {
	cam := scene3d.NewPerspectiveCamera(math3d.Vec3{Y: 1.2}, 1.2, 1, 0.1, 50)
	cam.LookAt(math3d.Vec3Zero(), math3d.Vec3{Z: -1})
	return cam
}

func TestRendererShadowResolutionOptions(t *testing.T) {
	r, _ := newShadowSettingsRenderer(t, "", "", "", RendererOptions{})
	if got := r.dirShadow.Resolution(); got != 512 {
		t.Fatalf("default directional shadow resolution = %d, want 512", got)
	}
	if got := r.spotShadow.Config().Resolution; got != 512 {
		t.Fatalf("default spot shadow resolution = %d, want 512", got)
	}
	if got := r.pointShadow.Config().FaceResolution; got != 256 {
		t.Fatalf("default point shadow face resolution = %d, want 256", got)
	}
	custom, _ := newShadowSettingsRenderer(t, "", "", "", RendererOptions{ShadowResolution: 2048, PointShadowResolution: 128})
	if got := custom.dirShadow.Resolution(); got != 2048 {
		t.Fatalf("directional shadow resolution = %d, want 2048", got)
	}
	if got := custom.spotShadow.Config().Resolution; got != 2048 {
		t.Fatalf("spot shadow resolution = %d, want 2048", got)
	}
	if got := custom.pointShadow.Config().FaceResolution; got != 128 {
		t.Fatalf("point shadow face resolution = %d, want 128", got)
	}
	depth := func(res uint32) int64 { return int64(res) * int64(res) * 4 }
	want := 2*(depth(2048)-depth(512)) + 6*(depth(128)-depth(256))
	// sceneTextureBytes is what RenderStats.TextureBytes reports when render3d tracks no resources.
	if got := int64(custom.sceneTextureBytes()) - int64(r.sceneTextureBytes()); got != want {
		t.Fatalf("scene texture bytes difference = %d, want %d (the real shadow map sizes)", got, want)
	}
}

func TestRendererRejectsInvalidShadowResolution(t *testing.T) {
	doc, err := sceneformat.Parse([]byte("version: 4\nname: empty\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	built, err := Build(doc, scene3d.NewNode("root"), nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	sr := gpu.NewSoftwareRenderer(8, 8, gpu.FormatDepth24Plus)
	defer sr.Close()
	for _, opts := range []RendererOptions{{ShadowResolution: 500}, {ShadowResolution: 8}, {ShadowResolution: 16384}, {PointShadowResolution: 300}} {
		if r, err := NewRenderer(nil, sr.Device(), built, opts); err == nil {
			_ = r.Close()
			t.Errorf("NewRenderer(%+v) succeeded, want an error", opts)
		}
	}
}

func TestRendererReadsLightShadowBiasAndOpacity(t *testing.T) {
	r, _ := newShadowSettingsRenderer(t,
		"\n          shadow: {bias: 0.004, normalBias: 0.05, opacity: 0.4}",
		"\n          shadow: {bias: 0.003, normalBias: 0.07}",
		"\n          shadow: {bias: 0.006, normalBias: 0.09}",
		RendererOptions{})
	if _, err := r.PrepareScene(shadowTestCamera()); err != nil {
		t.Fatalf("PrepareScene: %v", err)
	}
	if !r.dirShadowActive || !r.spotShadowActive || !r.ptShadowActive {
		t.Fatalf("shadows active = dir %v spot %v point %v, want all", r.dirShadowActive, r.spotShadowActive, r.ptShadowActive)
	}
	u := r.dirShadow.Uniforms()
	if u.DepthBias != 0.004 || u.NormalBias != 0.05 || u.Strength != 0.4 {
		t.Fatalf("directional uniforms bias %v normalBias %v strength %v, want 0.004 0.05 0.4", u.DepthBias, u.NormalBias, u.Strength)
	}
	f32 := func(b []byte) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b)) }
	if db, nb := f32(r.spotShadowScratch[64:]), f32(r.spotShadowScratch[68:]); db != 0.003 || nb != 0.07 {
		t.Fatalf("spot uniforms bias %v normalBias %v, want 0.003 0.07", db, nb)
	}
	if db, nb := f32(r.ptShadowScratch[16:]), f32(r.ptShadowScratch[20:]); db != 0.006 || nb != 0.09 {
		t.Fatalf("point uniforms bias %v normalBias %v, want 0.006 0.09", db, nb)
	}

	def, _ := newShadowSettingsRenderer(t, "", "", "", RendererOptions{})
	if _, err := def.PrepareScene(shadowTestCamera()); err != nil {
		t.Fatalf("PrepareScene: %v", err)
	}
	du := def.dirShadow.Uniforms()
	if du.DepthBias == 0.004 || du.NormalBias == 0.05 || du.Strength != 1 {
		t.Fatalf("default directional uniforms bias %v normalBias %v strength %v, want render3d defaults", du.DepthBias, du.NormalBias, du.Strength)
	}
}

func TestRendererLightShadowOpacityLightensRenderedShadow(t *testing.T) {
	render := func(sun string) uint8 {
		r, sr := newShadowSettingsRenderer(t, sun, "", "", RendererOptions{})
		cam := shadowTestCamera()
		if _, err := r.PrepareScene(cam); err != nil {
			t.Fatalf("PrepareScene: %v", err)
		}
		dev := sr.Device()
		enc := dev.BeginEncoder()
		r.RecordShadows(enc)
		pass := enc.BeginRenderPass(gpu.RenderPassDesc{
			ColorAttachments: []gpu.ColorAttachment{{LoadOp: gpu.LoadClear, StoreOp: gpu.StoreStore, ClearColor: core.RGB(0x000080)}},
			DepthStencil:     &gpu.DepthStencilAttachment{DepthLoadOp: gpu.LoadClear, DepthStoreOp: gpu.StoreDiscard, ClearDepth: 1},
		})
		r.Draw(pass)
		pass.End()
		dev.Submit(enc.Finish())
		sr.WaitIdle()
		if err := sr.LastError(); err != nil {
			t.Fatalf("software renderer: %v", err)
		}
		return sr.Image().RGBAAt(32, 32).R
	}
	full := render("")
	light := render("\n          shadow: {opacity: 0.3}")
	if int(light) < int(full)+40 {
		t.Fatalf("ground under the cube: opacity 0.3 gives R=%d, default gives R=%d, want the lighter shadow clearly brighter", light, full)
	}
}

func TestRendererLightShadowMaxDistanceFitsMapNearCamera(t *testing.T) {
	fit := func(sun string) (texelsPerMeter float32, farInside bool) {
		r, _ := newShadowSettingsRenderer(t, sun, "", "", RendererOptions{})
		if _, err := r.PrepareScene(shadowTestCamera()); err != nil {
			t.Fatalf("PrepareScene: %v", err)
		}
		if !r.dirShadowActive {
			t.Fatal("directional shadow inactive")
		}
		lvp := r.dirShadow.Uniforms().LightViewProj
		a, b := lvp.TransformPoint(math3d.Vec3{}), lvp.TransformPoint(math3d.Vec3{X: 1})
		// Clip space spans 2 units across the map's resolution.
		texelsPerMeter = float32(math.Abs(float64(b.X-a.X))) * 0.5 * float32(r.dirShadow.Resolution())
		far := lvp.TransformPoint(math3d.Vec3{X: 90})
		return texelsPerMeter, far.X >= -1 && far.X <= 1
	}
	whole, wholeFar := fit("")
	near, nearFar := fit("\n          shadow: {maxDistance: 8}")
	if !wholeFar {
		t.Fatal("without maxDistance the map must cover the whole 200 m ground")
	}
	if nearFar {
		t.Fatal("with maxDistance 8 a point 90 m from the camera must fall outside the shadow map")
	}
	if near < 8*whole {
		t.Fatalf("texels per meter: %v with maxDistance 8, %v without; want at least 8x sharper", near, whole)
	}
}

func TestDirectionalShadowRegionMatchesRendererFit(t *testing.T) {
	for _, tc := range []struct {
		name        string
		sun         string
		maxDistance float32
	}{
		{"whole scene", "", 0},
		{"maxDistance", "\n          shadow: {maxDistance: 8}", 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, _ := newShadowSettingsRenderer(t, tc.sun, "", "", RendererOptions{})
			cam := shadowTestCamera()
			if _, err := r.PrepareScene(cam); err != nil {
				t.Fatalf("PrepareScene: %v", err)
			}
			info := r.ShadowInfo().Directional
			if !info.Active || info.Extent <= 0 {
				t.Fatalf("ShadowInfo().Directional = %+v, want an active map with an extent", info)
			}

			// What a headless tool has: the built scene, the camera position and the light's maxDistance.
			bounds, ok := r.built.WorldBounds()
			if !ok {
				t.Fatal("WorldBounds: no visible drawable")
			}
			region, padding, ok := DirectionalShadowRegion(bounds, cam.Pos, tc.maxDistance)
			if !ok {
				t.Fatal("DirectionalShadowRegion: ok = false, want a region")
			}
			if tc.maxDistance == 0 {
				if region != bounds || padding != 0 {
					t.Fatalf("region %+v padding %v, want the whole bounds %+v and no padding", region, padding, bounds)
				}
			} else {
				if region == bounds {
					t.Fatalf("region %+v, want the 200 m bounds clipped to maxDistance %v", region, tc.maxDistance)
				}
				if want := bounds.Max.Sub(bounds.Min).Len(); padding != want {
					t.Fatalf("padding %v, want the bounds diagonal %v", padding, want)
				}
			}
			if want, _, _ := r.dirShadowRegion(cam.Pos, tc.maxDistance); region != want {
				t.Fatalf("region %+v, renderer fits %+v", region, want)
			}

			dir, _, _ := r.built.ShadowLights()
			cfg := render3d.DefaultDirectionalShadowConfig()
			cfg.Resolution = info.Resolution
			cfg.CasterPadding = padding
			extent, err := cfg.FitExtent(dir.Direction, region)
			if err != nil {
				t.Fatalf("FitExtent: %v", err)
			}
			if extent != info.Extent {
				t.Fatalf("extent from DirectionalShadowRegion = %v, ShadowInfo reports %v", extent, info.Extent)
			}
			lvp, err := cfg.FitBounds(dir.Direction, region)
			if err != nil {
				t.Fatalf("FitBounds: %v", err)
			}
			if got := r.dirShadow.Uniforms().LightViewProj; lvp != got {
				t.Fatalf("light view-projection from DirectionalShadowRegion = %v, renderer uses %v", lvp, got)
			}
		})
	}
}

func TestDirectionalShadowRegionWithoutDevice(t *testing.T) {
	bounds := math3d.AABB{Min: math3d.Vec3{X: -100, Y: -0.5, Z: -100}, Max: math3d.Vec3{X: 100, Y: 2.5, Z: 100}}
	diagonal := bounds.Max.Sub(bounds.Min).Len()
	eye := math3d.Vec3{Y: 1.2}
	for _, tc := range []struct {
		name        string
		bounds      math3d.AABB
		eye         math3d.Vec3
		maxDistance float32
		region      math3d.AABB
		padding     float32
		ok          bool
	}{
		{"no maxDistance", bounds, eye, 0, bounds, 0, true},
		{"negative maxDistance", bounds, eye, -1, bounds, 0, true},
		{"clipped", bounds, eye, 8, math3d.AABB{Min: math3d.Vec3{X: -8, Y: -0.5, Z: -8}, Max: math3d.Vec3{X: 8, Y: 2.5, Z: 8}}, diagonal, true},
		{"maxDistance wider than bounds", bounds, eye, 1000, bounds, diagonal, true},
		{"eye beyond maxDistance", bounds, math3d.Vec3{X: 500}, 8, math3d.AABB{}, 0, false},
		{"empty bounds", math3d.AABBEmpty(), eye, 8, math3d.AABB{}, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			region, padding, ok := DirectionalShadowRegion(tc.bounds, tc.eye, tc.maxDistance)
			if ok != tc.ok {
				t.Fatalf("ok = %v, want %v (region %+v)", ok, tc.ok, region)
			}
			if !ok {
				return
			}
			if region != tc.region || padding != tc.padding {
				t.Fatalf("region %+v padding %v, want %+v %v", region, padding, tc.region, tc.padding)
			}
		})
	}
}
