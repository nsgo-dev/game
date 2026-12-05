package scenemodel_test

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// renderImageDoc is a lit scene with a solid `sky: color` background, a shadow-casting sun, a box over a floor and two cameras.
func renderImageDoc(shadows bool) *sceneformat.SceneDoc {
	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Render Image",
		Environment: &sceneformat.EnvironmentDoc{
			Sky:              &sceneformat.SkyDoc{Kind: sceneformat.SkyColor, Color: "#3366ff"},
			AmbientColor:     "#ffffff",
			AmbientIntensity: sceneformat.Float32(0.1),
		},
		Layers: []sceneformat.LayerDoc{{
			Name: "world",
			Objects: []sceneformat.ObjectDoc{
				{ID: "sun", RotX: -1.2, RotY: 0.3, Light: &sceneformat.LightDoc{Kind: sceneformat.LightDirectional, Intensity: sceneformat.Float32(3), Shadows: shadows}},
				{ID: "floor", ScaleX: sceneformat.Float32(12), ScaleZ: sceneformat.Float32(12), Mesh: sceneformat.MeshPlane},
				{ID: "box", Y: 0.75, ScaleX: sceneformat.Float32(1.5), ScaleY: sceneformat.Float32(1.5), ScaleZ: sceneformat.Float32(1.5), Mesh: sceneformat.MeshBox},
				{ID: "cam_main", Y: 3, PosZ: 5, RotX: -0.5, Camera: &sceneformat.Camera3DDoc{Projection: sceneformat.ProjectionPerspective, FOV: sceneformat.Float32(50), Current: true}},
				{ID: "cam_top", Y: 8, RotX: -1.5, Camera: &sceneformat.Camera3DDoc{Projection: sceneformat.ProjectionPerspective, FOV: sceneformat.Float32(50)}},
			},
		}},
	}
}

func TestRenderImageMatchesSceneRenderPath(t *testing.T) {
	const w, h = 96, 64
	doc := renderImageDoc(true)
	got, err := scenemodel.RenderImage(doc, nil, scenemodel.RenderImageOptions{Width: w, Height: h})
	if err != nil {
		t.Fatalf("RenderImage: %v", err)
	}
	if b := got.Bounds(); b.Dx() != w || b.Dy() != h {
		t.Fatalf("RenderImage size = %dx%d, want %dx%d", b.Dx(), b.Dy(), w, h)
	}
	built, err := scenemodel.Build(doc, scene3d.NewScene().Root(), nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	cam, ok := built.ActiveCamera(float32(w) / h)
	if !ok {
		t.Fatal("ActiveCamera returned none")
	}
	// The reference path records shadows and clears to the scene's sky color, as the editor viewport does.
	want := renderSceneWithCamera(t, built, w, h, cam)
	if !bytes.Equal(got.Pix, want.Pix) {
		t.Fatal("RenderImage differs from the shadowed, sky-cleared scene render")
	}
	if c := got.RGBAAt(0, 0); c.R == 0 && c.G == 0 && c.B == 0 {
		t.Fatalf("top-left pixel = %v, want the scene's sky color, not black", c)
	}
}

func TestRenderImageDrawsShadows(t *testing.T) {
	const w, h = 96, 64
	lit, err := scenemodel.RenderImage(renderImageDoc(true), nil, scenemodel.RenderImageOptions{Width: w, Height: h})
	if err != nil {
		t.Fatalf("RenderImage with shadows: %v", err)
	}
	plain, err := scenemodel.RenderImage(renderImageDoc(false), nil, scenemodel.RenderImageOptions{Width: w, Height: h})
	if err != nil {
		t.Fatalf("RenderImage without shadows: %v", err)
	}
	if bytes.Equal(lit.Pix, plain.Pix) {
		t.Fatal("a shadow-casting sun renders the same as one without shadows")
	}
}

func TestRenderImageCameraSelection(t *testing.T) {
	const w, h = 48, 32
	main, err := scenemodel.RenderImage(renderImageDoc(false), nil, scenemodel.RenderImageOptions{Width: w, Height: h})
	if err != nil {
		t.Fatalf("RenderImage active camera: %v", err)
	}
	top, err := scenemodel.RenderImage(renderImageDoc(false), nil, scenemodel.RenderImageOptions{Width: w, Height: h, CameraID: "cam_top"})
	if err != nil {
		t.Fatalf("RenderImage cam_top: %v", err)
	}
	if bytes.Equal(main.Pix, top.Pix) {
		t.Fatal("CameraID cam_top renders the same frame as the active camera")
	}
	if _, err := scenemodel.RenderImage(renderImageDoc(false), nil, scenemodel.RenderImageOptions{Width: w, Height: h, CameraID: "missing"}); err == nil || !strings.Contains(err.Error(), "camera not found: missing") {
		t.Fatalf("RenderImage missing camera error = %v, want camera not found", err)
	}
	noCam := &sceneformat.SceneDoc{Version: sceneformat.CurrentVersion, Name: "Empty", Layers: []sceneformat.LayerDoc{{Name: "world", Objects: []sceneformat.ObjectDoc{{ID: "box", Mesh: sceneformat.MeshBox}}}}}
	if _, err := scenemodel.RenderImage(noCam, nil, scenemodel.RenderImageOptions{Width: w, Height: h}); err == nil || !strings.Contains(err.Error(), "no active camera") {
		t.Fatalf("RenderImage without camera error = %v, want no active camera", err)
	}
	if _, err := scenemodel.RenderImage(nil, nil, scenemodel.RenderImageOptions{}); err == nil {
		t.Fatal("RenderImage(nil) succeeded, want error")
	}
}

func TestRenderImageMSAADrawsScene(t *testing.T) {
	const w, h = 96, 64
	single, err := scenemodel.RenderImage(renderImageDoc(true), nil, scenemodel.RenderImageOptions{Width: w, Height: h})
	if err != nil {
		t.Fatalf("RenderImage msaa 1: %v", err)
	}
	multi, err := scenemodel.RenderImage(renderImageDoc(true), nil, scenemodel.RenderImageOptions{Width: w, Height: h, MSAA: 4})
	if err != nil {
		t.Fatalf("RenderImage msaa 4: %v", err)
	}
	// The box sits at the frame's center: a 4x frame must draw it as the single-sampled frame does, not leave only the sky.
	if got, want := multi.RGBAAt(w/2, h/2), single.RGBAAt(w/2, h/2); got != want {
		t.Fatalf("msaa 4 center pixel = %v, want %v from the single-sampled frame", got, want)
	}
	if multi.RGBAAt(w/2, h/2) == multi.RGBAAt(0, 0) {
		t.Fatal("msaa 4 center pixel equals the sky, want the box")
	}
}

// glowDoc is renderImageDoc without the floor, with a brighter sun and a dark sky, so the lit box is the only surface above an HDR threshold and every pixel around its silhouette is sky.
func glowDoc(glow *sceneformat.GlowDoc) *sceneformat.SceneDoc {
	doc := renderImageDoc(false)
	doc.Environment.Sky.Color = "#101010"
	doc.Environment.Glow = glow
	objs := doc.Layers[0].Objects[:0]
	for _, o := range doc.Layers[0].Objects {
		switch o.ID {
		case "floor":
			continue
		case "sun":
			o.Light.Intensity = sceneformat.Float32(8)
		}
		objs = append(objs, o)
	}
	doc.Layers[0].Objects = objs
	return doc
}

// glowAt is a full-resolution glow with a hard cutoff at threshold, intensity 2 and a 3-pixel radius.
func glowAt(threshold float32) *sceneformat.GlowDoc {
	return &sceneformat.GlowDoc{
		Intensity: sceneformat.Float32(2),
		Threshold: sceneformat.Float32(threshold),
		SoftKnee:  sceneformat.Float32(0),
		Radius:    sceneformat.Int(3),
		HalfRes:   sceneformat.Bool(false),
	}
}

func TestRenderImageAppliesEnvironmentGlow(t *testing.T) {
	const w, h = 96, 64
	for _, msaa := range []int{1, 4} {
		t.Run(fmt.Sprintf("msaa%d", msaa), func(t *testing.T) {
			// The same HDR path without glow, so the only difference is the bloom pass.
			plain, err := scenemodel.RenderImage(glowDoc(nil), nil, scenemodel.RenderImageOptions{Width: w, Height: h, MSAA: msaa, HDR: true})
			if err != nil {
				t.Fatalf("RenderImage without glow: %v", err)
			}
			// A threshold above 1 selects only HDR radiance, which an image tone-mapped to 8 bits no longer has.
			glowing, err := scenemodel.RenderImage(glowDoc(glowAt(1.5)), nil, scenemodel.RenderImageOptions{Width: w, Height: h, MSAA: msaa})
			if err != nil {
				t.Fatalf("RenderImage with glow: %v", err)
			}
			sky := plain.RGBAAt(0, 0)
			if c := glowing.RGBAAt(0, 0); c != sky {
				t.Fatalf("corner pixel far from the box = %v with glow, want the sky %v", c, sky)
			}
			halo := 0
			for y := range h {
				for x := range w {
					p, g := plain.RGBAAt(x, y), glowing.RGBAAt(x, y)
					if p == sky && int(g.R)+int(g.G)+int(g.B) > int(p.R)+int(p.G)+int(p.B)+6 {
						halo++
					}
				}
			}
			if halo == 0 {
				t.Fatal("no sky pixel next to the box got brighter: the glow drew no halo outside the silhouette")
			}
		})
	}
}

func TestRenderImageGlowRespectsThreshold(t *testing.T) {
	const w, h = 96, 64
	plain, err := scenemodel.RenderImage(glowDoc(nil), nil, scenemodel.RenderImageOptions{Width: w, Height: h, HDR: true})
	if err != nil {
		t.Fatalf("RenderImage without glow: %v", err)
	}
	// Nothing in the scene reaches this threshold, so the bloom pass adds nothing.
	high, err := scenemodel.RenderImage(glowDoc(glowAt(1000)), nil, scenemodel.RenderImageOptions{Width: w, Height: h})
	if err != nil {
		t.Fatalf("RenderImage with a high threshold: %v", err)
	}
	if !bytes.Equal(plain.Pix, high.Pix) {
		t.Fatal("a glow threshold above every pixel changed the frame")
	}
}

func TestRenderImageGlowEdgeCases(t *testing.T) {
	const w, h = 48, 32
	// A scene without an environment block is valid and has no glow.
	noEnv := renderImageDoc(false)
	noEnv.Environment = nil
	if _, err := scenemodel.RenderImage(noEnv, nil, scenemodel.RenderImageOptions{Width: w, Height: h}); err != nil {
		t.Fatalf("RenderImage without environment: %v", err)
	}
	// Unlit shading draws display colors and no glow, as the editor's unlit view does.
	unlit, err := scenemodel.RenderImage(glowDoc(nil), nil, scenemodel.RenderImageOptions{Width: w, Height: h, Shading: scenemodel.ShadingUnlit})
	if err != nil {
		t.Fatalf("RenderImage unlit: %v", err)
	}
	unlitGlow, err := scenemodel.RenderImage(glowDoc(glowAt(0)), nil, scenemodel.RenderImageOptions{Width: w, Height: h, Shading: scenemodel.ShadingUnlit})
	if err != nil {
		t.Fatalf("RenderImage unlit with glow: %v", err)
	}
	if !bytes.Equal(unlit.Pix, unlitGlow.Pix) {
		t.Fatal("unlit shading drew the environment glow")
	}
}
