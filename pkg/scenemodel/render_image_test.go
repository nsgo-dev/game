package scenemodel_test

import (
	"bytes"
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

func TestImageRendererRendersBuiltSceneRepeatedly(t *testing.T) {
	const w, h = 48, 32
	built, err := scenemodel.Build(renderImageDoc(false), scene3d.NewScene().Root(), nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	renderer, err := scenemodel.NewImageRenderer(built, scenemodel.RenderImageOptions{Width: w, Height: h})
	if err != nil {
		t.Fatalf("NewImageRenderer: %v", err)
	}
	defer renderer.Close()
	first, err := renderer.Render("")
	if err != nil {
		t.Fatalf("first Render: %v", err)
	}
	second, err := renderer.Render("")
	if err != nil {
		t.Fatalf("second Render: %v", err)
	}
	if !bytes.Equal(first.Pix, second.Pix) {
		t.Fatal("reusing ImageRenderer changed a deterministic frame")
	}
}
