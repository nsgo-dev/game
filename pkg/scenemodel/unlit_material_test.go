package scenemodel_test

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
)

// unlitSky is the solid sky color of the unlit material scenes, and unlitOrange the sRGB base color of their unlit and lit materials.
var (
	unlitSky    = color.RGBA{R: 0x20, G: 0x30, B: 0x40, A: 0xff}
	unlitOrange = color.RGBA{R: 0xff, G: 0x88, B: 0x00, A: 0xff}
)

// unlitAssets holds the materials of the #3216 repro: the same orange as `shading: unlit`, as `unlit: true`, lit, and half transparent unlit, plus an unlit textured material over a solid green texture.
func unlitAssets(t *testing.T) *scenemodel.Assets {
	t.Helper()
	tex := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			tex.SetNRGBA(x, y, color.NRGBA{R: 0x33, G: 0xcc, B: 0x66, A: 0xff})
		}
	}
	var png strings.Builder
	writePNG(t, &png, tex)
	return scenemodel.NewAssets(fstest.MapFS{
		"materials/flat.material.yaml":     {Data: []byte("type: material\nversion: 1\nbaseColor: '#ff8800'\nshading: unlit\n")},
		"materials/flag.material.yaml":     {Data: []byte("type: material\nversion: 1\nbaseColor: '#ff8800'\nunlit: true\n")},
		"materials/flat_lit.material.yaml": {Data: []byte("type: material\nversion: 1\nbaseColor: '#ff8800'\n")},
		"materials/glass.material.yaml":    {Data: []byte("type: material\nversion: 1\nbaseColor: '#ff8800'\nopacity: 0.5\nshading: unlit\n")},
		"materials/screen.material.yaml":   {Data: []byte("type: material\nversion: 1\nbaseColor: '#ffffff'\ntexture: textures/green.png\nshading: unlit\n")},
		"textures/green.png":               {Data: []byte(png.String())},
	})
}

// unlitDoc is the #3216 repro scene: a shadow-casting sun, a camera and objects, under a solid sky with tone mapping none, exposure 1 and fog.
func unlitDoc(fog *sceneformat.FogDoc, objects ...sceneformat.ObjectDoc) *sceneformat.SceneDoc {
	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Unlit",
		Environment: &sceneformat.EnvironmentDoc{
			Sky:         &sceneformat.SkyDoc{Kind: sceneformat.SkyColor, Color: "#203040"},
			Tonemapping: sceneformat.TonemapNone,
			Exposure:    sceneformat.Float32(1),
			Fog:         fog,
		},
		Layers: []sceneformat.LayerDoc{{
			Name: "world",
			Objects: append([]sceneformat.ObjectDoc{
				{ID: "sun", RotX: -0.9, RotY: 0.5, Light: &sceneformat.LightDoc{Kind: sceneformat.LightDirectional, Intensity: sceneformat.Float32(3), Shadows: true}},
				{ID: "cam", Y: 1.5, PosZ: 4, RotX: -0.3, Camera: &sceneformat.Camera3DDoc{Projection: sceneformat.ProjectionPerspective, FOV: sceneformat.Float32(50), Near: sceneformat.Float32(0.1), Far: sceneformat.Float32(100), Current: true}},
			}, objects...),
		}},
	}
}

func ball(id, material string, x float32) sceneformat.ObjectDoc {
	return sceneformat.ObjectDoc{ID: id, X: x, Y: 0.5, Mesh: sceneformat.MeshSphere, Material: material}
}

func renderUnlit(t *testing.T, doc *sceneformat.SceneDoc, assets scenemodel.ModelResolver, hdr bool) *image.RGBA {
	t.Helper()
	img, err := scenemodel.RenderImage(doc, assets, scenemodel.RenderImageOptions{Width: 96, Height: 64, HDR: hdr})
	if err != nil {
		t.Fatalf("RenderImage: %v", err)
	}
	return img
}

func near(a, b color.RGBA, tol uint8) bool {
	return absDiff(a.R, b.R) <= tol && absDiff(a.G, b.G) <= tol && absDiff(a.B, b.B) <= tol
}

// flatPixels returns how many pixels of img are within tol of want, failing the test on any pixel that is neither want nor the sky.
func flatPixels(t *testing.T, img *image.RGBA, want color.RGBA, tol uint8) int {
	t.Helper()
	n := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.RGBAAt(x, y)
			switch {
			case near(c, want, tol):
				n++
			case near(c, unlitSky, 1):
			default:
				t.Fatalf("pixel (%d, %d) = %v, want the flat %v or the sky %v", x, y, c, want, unlitSky)
			}
		}
	}
	return n
}

// TestUnlitMaterialDrawsItsBaseColor renders the #3216 repro: a sphere whose material says `shading: unlit` or `unlit: true` is a flat disc of its sRGB base color, mirrored or not and through the HDR post path too, while the same material without the flag is shaded, and both draw side by side in one frame.
func TestUnlitMaterialDrawsItsBaseColor(t *testing.T) {
	assets := unlitAssets(t)
	unlit := renderUnlit(t, unlitDoc(nil, ball("unlit_ball", "materials/flat.material.yaml", 0.8)), assets, false)
	n := flatPixels(t, unlit, unlitOrange, 1)
	if n < 50 {
		t.Fatalf("unlit sphere covers %d pixels, want at least 50", n)
	}
	for name, doc := range map[string]*sceneformat.SceneDoc{
		"unlit: true": unlitDoc(nil, ball("unlit_ball", "materials/flag.material.yaml", 0.8)),
		"mirrored":    unlitDoc(nil, sceneformat.ObjectDoc{ID: "unlit_ball", X: 0.8, Y: 0.5, ScaleX: sceneformat.Float32(-1), Mesh: sceneformat.MeshSphere, Material: "materials/flat.material.yaml"}),
	} {
		if got := flatPixels(t, renderUnlit(t, doc, assets, false), unlitOrange, 1); got != n {
			t.Errorf("%s: unlit sphere covers %d pixels, want %d", name, got, n)
		}
	}
	// Under RendererOptions.LinearOutput the part is written as linear light and encoded once by the resolve.
	if got := flatPixels(t, renderUnlit(t, unlitDoc(nil, ball("unlit_ball", "materials/flat.material.yaml", 0.8)), assets, true), unlitOrange, 2); got != n {
		t.Errorf("HDR: unlit sphere covers %d pixels, want %d", got, n)
	}

	lit := renderUnlit(t, unlitDoc(nil, ball("lit_ball", "materials/flat_lit.material.yaml", -0.8)), assets, false)
	shades := map[color.RGBA]bool{}
	b := lit.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if c := lit.RGBAAt(x, y); !near(c, unlitSky, 1) {
				shades[c] = true
			}
		}
	}
	if len(shades) < 10 {
		t.Fatalf("lit sphere shows %d colors, want a shaded sphere", len(shades))
	}

	mixed := renderUnlit(t, unlitDoc(nil, ball("lit_ball", "materials/flat_lit.material.yaml", -0.8), ball("unlit_ball", "materials/flat.material.yaml", 0.8)), assets, false)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if c := unlit.RGBAAt(x, y); near(c, unlitOrange, 1) && !near(mixed.RGBAAt(x, y), c, 1) {
				t.Fatalf("mixed scene pixel (%d, %d) = %v, want the unlit sphere's %v", x, y, mixed.RGBAAt(x, y), c)
			}
			if c := lit.RGBAAt(x, y); !near(c, unlitSky, 1) && near(mixed.RGBAAt(x, y), unlitOrange, 1) {
				t.Fatalf("mixed scene pixel (%d, %d) of the lit sphere is the flat unlit color", x, y)
			}
		}
	}
}

// TestUnlitMaterialIsFoggedBlendedAndTextured checks the rest of an unlit part's look: scene fog still covers it, a half transparent one blends over the sky, a texture multiplies its base color, and it still casts a shadow on a lit floor.
func TestUnlitMaterialIsFoggedBlendedAndTextured(t *testing.T) {
	assets := unlitAssets(t)
	clear := renderUnlit(t, unlitDoc(nil, ball("unlit_ball", "materials/flat.material.yaml", 0.8)), assets, false)
	fogged := renderUnlit(t, unlitDoc(&sceneformat.FogDoc{Mode: sceneformat.FogLinear, Color: "#ffffff", Start: 0, End: 8}, ball("unlit_ball", "materials/flat.material.yaml", 0.8)), assets, false)
	b := clear.Bounds()
	checked := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if !near(clear.RGBAAt(x, y), unlitOrange, 1) {
				continue
			}
			checked++
			if c := fogged.RGBAAt(x, y); c.B < 0x40 {
				t.Fatalf("fogged unlit pixel (%d, %d) = %v, want it pulled toward the white fog", x, y, c)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no unlit sphere pixel to compare under fog")
	}

	half := color.RGBA{R: 0x8f, G: 0x5c, B: 0x20, A: 0xff}
	if n := flatPixels(t, renderUnlit(t, unlitDoc(nil, ball("glass", "materials/glass.material.yaml", 0.8)), assets, false), half, 2); n != checked {
		t.Errorf("half transparent unlit sphere covers %d pixels of %v, want %d", n, half, checked)
	}

	screen := sceneformat.ObjectDoc{ID: "screen", Y: 0.2, ScaleX: sceneformat.Float32(2), ScaleZ: sceneformat.Float32(2), Mesh: sceneformat.MeshPlane, Material: "materials/screen.material.yaml"}
	if n := flatPixels(t, renderUnlit(t, unlitDoc(nil, screen), assets, false), color.RGBA{R: 0x33, G: 0xcc, B: 0x66, A: 0xff}, 1); n < 50 {
		t.Errorf("textured unlit plane covers %d pixels, want at least 50", n)
	}

	floor := sceneformat.ObjectDoc{ID: "floor", ScaleX: sceneformat.Float32(8), ScaleZ: sceneformat.Float32(8), Mesh: sceneformat.MeshPlane, Material: "materials/flat_lit.material.yaml"}
	caster := ball("unlit_ball", "materials/flat.material.yaml", 0.8)
	caster.Y = 1
	shadowed := renderUnlit(t, unlitDoc(nil, floor, caster), assets, false)
	caster.CastShadow = sceneformat.CastShadowOff
	unshadowed := renderUnlit(t, unlitDoc(nil, floor, caster), assets, false)
	if string(shadowed.Pix) == string(unshadowed.Pix) {
		t.Error("an unlit sphere casts no shadow on the lit floor")
	}
}

// TestUnlitMaterialFromGLTF draws the Khronos UnlitTest sample as a scene model: KHR_materials_unlit makes both objects flat #FF7F00 and #007FFF with no shading.
func TestUnlitMaterialFromGLTF(t *testing.T) {
	const w, h = 128, 96
	assets := scenemodel.NewAssets(os.DirFS(filepath.Join("..", "gltf", "testdata", "khronos", "UnlitTest", "glTF")))
	doc := unlitDoc(nil, sceneformat.ObjectDoc{ID: "sample", Model: "UnlitTest.gltf"})
	built, err := scenemodel.Build(doc, scene3d.NewScene().Root(), assets)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	cam := scene3d.NewPerspectiveCamera(math3d.Vec3{X: 2.2, Y: 3.0, Z: 6.5}, math3d.DegToRad(45), float32(w)/h, 0.1, 40)
	cam.LookAt(math3d.Vec3Zero(), math3d.Vec3Up())
	img := renderSceneWithCamera(t, built, w, h, cam)
	orange, blue := color.RGBA{R: 0xff, G: 0x7f, A: 0xff}, color.RGBA{G: 0x7f, B: 0xff, A: 0xff}
	var nOrange, nBlue int
	for y := range h {
		for x := range w {
			switch c := img.RGBAAt(x, y); {
			case near(c, orange, 1):
				nOrange++
			case near(c, blue, 1):
				nBlue++
			case near(c, unlitSky, 1):
			default:
				t.Fatalf("pixel (%d, %d) = %v, want the sky or a flat sample color", x, y, c)
			}
		}
	}
	if nOrange < 100 || nBlue < 100 {
		t.Fatalf("orange %d and blue %d pixels, want both objects drawn", nOrange, nBlue)
	}
}

// TestRendererAddDrawsUnlitParts adds a Built holding an unlit part to a renderer made for a scene without one, which must make the unlit material pipelines on the next Prepare instead of dropping the part.
func TestRendererAddDrawsUnlitParts(t *testing.T) {
	const w, h = 96, 64
	assets := unlitAssets(t)
	want := renderUnlit(t, unlitDoc(nil, ball("unlit_ball", "materials/flat.material.yaml", 0.8)), assets, false)
	if n := flatPixels(t, want, unlitOrange, 1); n < 50 {
		t.Fatalf("reference unlit sphere covers %d pixels, want at least 50", n)
	}

	sc := scene3d.NewScene()
	base, err := scenemodel.Build(unlitDoc(nil), sc.Root(), assets)
	if err != nil {
		t.Fatalf("Build base: %v", err)
	}
	extra, err := scenemodel.Build(&sceneformat.SceneDoc{Version: sceneformat.CurrentVersion, Name: "Extra", Layers: []sceneformat.LayerDoc{{Name: "world", Objects: []sceneformat.ObjectDoc{ball("unlit_ball", "materials/flat.material.yaml", 0.8)}}}}, sc.Root(), assets)
	if err != nil {
		t.Fatalf("Build extra: %v", err)
	}
	sr := gpu.NewSoftwareRenderer(w, h, gpu.FormatDepth24Plus)
	t.Cleanup(sr.Close)
	dev := sr.Device()
	r, err := scenemodel.NewRenderer(nil, dev, base, scenemodel.RendererOptions{Label: "unlit-add"})
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })
	if _, err := r.Add(extra); err != nil {
		t.Fatalf("Add: %v", err)
	}
	cam, ok := base.ActiveCamera(float32(w) / h)
	if !ok {
		t.Fatal("no active camera")
	}
	if _, err := r.PrepareScene(cam); err != nil {
		t.Fatalf("PrepareScene: %v", err)
	}
	enc := dev.BeginEncoder()
	r.RecordShadows(enc)
	pass := enc.BeginRenderPass(gpu.RenderPassDesc{
		Label:            "unlit-add",
		ColorAttachments: []gpu.ColorAttachment{{LoadOp: gpu.LoadClear, StoreOp: gpu.StoreStore, ClearColor: r.ClearColor(core.RGB(0))}},
		DepthStencil:     &gpu.DepthStencilAttachment{DepthLoadOp: gpu.LoadClear, DepthStoreOp: gpu.StoreDiscard, ClearDepth: 1},
	})
	r.Draw(pass)
	pass.End()
	dev.Submit(enc.Finish())
	sr.WaitIdle()
	if err := sr.LastError(); err != nil {
		t.Fatalf("software renderer: %v", err)
	}
	got := sr.Image()
	for y := range h {
		for x := range w {
			if c := want.RGBAAt(x, y); near(c, unlitOrange, 1) {
				if g := got.RGBAAt(x, y); !near(color.RGBA{R: g.R, G: g.G, B: g.B, A: 0xff}, c, 1) {
					t.Fatalf("added unlit part pixel (%d, %d) = %v, want %v", x, y, g, c)
				}
			}
		}
	}
}
