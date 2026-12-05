package scenemodel_test

import (
	"bytes"
	"image"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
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

func TestRenderImageAppliesVignetteScreenEffect(t *testing.T) {
	const w, h = 96, 64
	plainDoc := renderImageDoc(false)
	vignetteDoc := renderImageDoc(false)
	vignetteDoc.Environment.ScreenEffects = []sceneformat.ScreenEffectDoc{{
		Effect:   "vignette",
		Uniforms: map[string]any{"strength": 1.0, "radius": 0.2, "softness": 0.4},
	}}
	plain, err := scenemodel.RenderImage(plainDoc, nil, scenemodel.RenderImageOptions{Width: w, Height: h})
	if err != nil {
		t.Fatalf("RenderImage plain: %v", err)
	}
	effected, err := scenemodel.RenderImage(vignetteDoc, nil, scenemodel.RenderImageOptions{Width: w, Height: h})
	if err != nil {
		t.Fatalf("RenderImage vignette: %v", err)
	}
	if got, want := effected.RGBAAt(w/2, h/2), plain.RGBAAt(w/2, h/2); got != want {
		t.Fatalf("vignette center pixel = %v, want unchanged %v", got, want)
	}
	corner, plainCorner := effected.RGBAAt(0, 0), plain.RGBAAt(0, 0)
	if corner == plainCorner || corner.R >= plainCorner.R || corner.G >= plainCorner.G || corner.B >= plainCorner.B {
		t.Fatalf("vignette corner = %v, want darker than %v", corner, plainCorner)
	}
	built, err := scenemodel.Build(vignetteDoc, scene3d.NewScene().Root(), nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	cam, ok := built.ActiveCamera(float32(w) / h)
	if !ok {
		t.Fatal("ActiveCamera returned none")
	}
	base := renderSceneWithCamera(t, built, w, h, cam)
	viaHelper, err := built.ApplyScreenEffects(base)
	if err != nil {
		t.Fatalf("ApplyScreenEffects: %v", err)
	}
	if !bytes.Equal(effected.Pix, viaHelper.Pix) {
		t.Fatal("RenderImage and ApplyScreenEffects differ")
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

// vignetteScreenEffect is the strong vignette the screen-effect tests add, dark enough to change the corner of any frame.
func vignetteScreenEffect() []sceneformat.ScreenEffectDoc {
	return []sceneformat.ScreenEffectDoc{{Effect: "vignette", Uniforms: map[string]any{"strength": 1.0, "radius": 0.2, "softness": 0.4}}}
}

func TestRenderImageAppliesScreenEffectsOnHDRPath(t *testing.T) {
	const w, h = 96, 64
	for _, tc := range []struct {
		name   string
		adjust bool
		opts   scenemodel.RenderImageOptions
	}{
		{name: "adjustments", adjust: true, opts: scenemodel.RenderImageOptions{Width: w, Height: h}},
		{name: "opts.HDR", opts: scenemodel.RenderImageOptions{Width: w, Height: h, HDR: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plainDoc, vignetteDoc := renderImageDoc(false), renderImageDoc(false)
			if tc.adjust {
				plainDoc.Environment.Adjustments = &sceneformat.ColorAdjustDoc{Brightness: 1}
				vignetteDoc.Environment.Adjustments = &sceneformat.ColorAdjustDoc{Brightness: 1}
			}
			vignetteDoc.Environment.ScreenEffects = vignetteScreenEffect()
			plain, err := scenemodel.RenderImage(plainDoc, nil, tc.opts)
			if err != nil {
				t.Fatalf("RenderImage plain: %v", err)
			}
			effected, err := scenemodel.RenderImage(vignetteDoc, nil, tc.opts)
			if err != nil {
				t.Fatalf("RenderImage vignette: %v", err)
			}
			if got, want := effected.RGBAAt(w/2, h/2), plain.RGBAAt(w/2, h/2); got != want {
				t.Fatalf("vignette center pixel = %v, want unchanged %v", got, want)
			}
			corner, plainCorner := effected.RGBAAt(0, 0), plain.RGBAAt(0, 0)
			if corner.R >= plainCorner.R || corner.G >= plainCorner.G || corner.B >= plainCorner.B {
				t.Fatalf("plain corner %v vignette corner %v, want the vignette to darken it", plainCorner, corner)
			}
		})
	}
}

func TestRendererApplyScreenEffectsMatchesRenderImage(t *testing.T) {
	const w, h = 96, 64
	doc := renderImageDoc(false)
	doc.Environment.ScreenEffects = vignetteScreenEffect()
	want, err := scenemodel.RenderImage(doc, nil, scenemodel.RenderImageOptions{Width: w, Height: h})
	if err != nil {
		t.Fatalf("RenderImage: %v", err)
	}
	built, err := scenemodel.Build(doc, scene3d.NewScene().Root(), nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	cam, ok := built.ActiveCamera(float32(w) / h)
	if !ok {
		t.Fatal("ActiveCamera returned none")
	}
	sr := gpu.NewSoftwareRendererWithConfig(w, h, gpu.FormatRGBA8Unorm, gpu.FormatDepth24Plus, 1)
	t.Cleanup(sr.Close)
	dev := sr.Device()
	r, err := scenemodel.NewRenderer(nil, dev, built, scenemodel.RendererOptions{ColorFormat: gpu.FormatRGBA8Unorm, DepthFormat: gpu.FormatDepth24Plus})
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	r.SetViewport(w, h)
	if _, err := r.PrepareScene(cam); err != nil {
		t.Fatalf("PrepareScene: %v", err)
	}
	enc := dev.BeginEncoder()
	r.RecordShadows(enc)
	pass := enc.BeginRenderPass(gpu.RenderPassDesc{
		ColorAttachments: []gpu.ColorAttachment{{LoadOp: gpu.LoadClear, StoreOp: gpu.StoreStore, ClearColor: r.ClearColor(core.RGB(0x000000))}},
		DepthStencil:     &gpu.DepthStencilAttachment{DepthLoadOp: gpu.LoadClear, DepthStoreOp: gpu.StoreDiscard, ClearDepth: 1},
	})
	r.DrawSky(pass)
	r.Draw(pass)
	pass.End()
	dev.Submit(enc.Finish())
	sr.WaitIdle()
	if err := sr.LastError(); err != nil {
		t.Fatalf("software renderer: %v", err)
	}
	src := sr.Image()
	frame := image.NewRGBA(src.Bounds())
	copy(frame.Pix, src.Pix)
	got, err := r.ApplyScreenEffects(frame)
	if err != nil {
		t.Fatalf("Renderer.ApplyScreenEffects: %v", err)
	}
	if !bytes.Equal(got.Pix, want.Pix) {
		d, x, y := maxChannelDiff(got, want)
		t.Fatalf("Renderer.ApplyScreenEffects differs from RenderImage by %d at (%d, %d)", d, x, y)
	}

	// A closed or nil renderer has no scene, so it returns the frame untouched.
	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	untouched := image.NewRGBA(image.Rect(0, 0, w, h))
	copy(untouched.Pix, src.Pix)
	for name, rr := range map[string]*scenemodel.Renderer{"closed": r, "nil": nil} {
		out, err := rr.ApplyScreenEffects(untouched)
		if err != nil || out != untouched || !bytes.Equal(out.Pix, src.Pix) {
			t.Fatalf("%s Renderer.ApplyScreenEffects = (%p, %v), want the frame unchanged", name, out, err)
		}
	}
}
