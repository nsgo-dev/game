package scenemodel

import (
	"errors"
	"fmt"
	"image"

	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
)

// RenderImageOptions configures RenderImage.
type RenderImageOptions struct {
	Width, Height int
	CameraID      string
	Shading       Shading
	MSAA          int
	// HDR renders the scene into a linear HDR target and resolves it with a PostTarget, which applies the environment's color adjustments and LUT. RenderImage takes this path by itself when the scene sets environment.adjustments; without adjustments it stays within 2/255 per channel of the default in-shader tone map. It needs ShadingLit.
	HDR bool
}

// RenderImage builds a scene and renders one deterministic frame with the software GPU.
// The scene must contain a visible 3D camera unless CameraID names one explicitly.
func RenderImage(doc *sceneformat.SceneDoc, assets ModelResolver, opts RenderImageOptions) (*image.RGBA, error) {
	if doc == nil {
		return nil, errors.New("scenemodel: nil scene")
	}
	if opts.Width <= 0 {
		opts.Width = 1280
	}
	if opts.Height <= 0 {
		opts.Height = 720
	}
	if opts.MSAA <= 0 {
		opts.MSAA = 1
	}
	scene := scene3d.NewScene()
	built, err := Build(doc, scene.Root(), assets)
	if err != nil {
		return nil, err
	}
	var cam *scene3d.Camera
	if opts.CameraID != "" {
		for _, c := range built.Cameras {
			if c != nil && c.Object == opts.CameraID {
				cam = c.SceneCamera(float32(opts.Width) / float32(opts.Height))
				break
			}
		}
		if cam == nil {
			return nil, errors.New("scenemodel: camera not found: " + opts.CameraID)
		}
	} else {
		var ok bool
		cam, ok = built.ActiveCamera(float32(opts.Width) / float32(opts.Height))
		if !ok {
			return nil, errors.New("scenemodel: scene has no active camera")
		}
	}
	if opts.HDR || (doc.Environment != nil && doc.Environment.Adjustments != nil && opts.Shading == ShadingLit) {
		return renderImageHDR(built, cam, opts)
	}
	sr := gpu.NewSoftwareRendererWithConfig(opts.Width, opts.Height, gpu.FormatRGBA8Unorm, gpu.FormatDepth24Plus, opts.MSAA)
	defer sr.Close()
	r, err := NewRenderer(nil, sr.Device(), built, RendererOptions{ColorFormat: gpu.FormatRGBA8Unorm, DepthFormat: gpu.FormatDepth24Plus, SampleCount: opts.MSAA})
	if err != nil {
		return nil, err
	}
	defer r.Close()
	// A pipeline whose sample count differs from the pass's draws nothing, so refuse rather than write an empty frame.
	if got := r.SampleCount(); got != opts.MSAA {
		return nil, fmt.Errorf("scenemodel: renderer uses %d samples per pixel, want %d", got, opts.MSAA)
	}
	if err := r.SetShading(opts.Shading); err != nil {
		return nil, err
	}
	r.SetViewport(float32(opts.Width), float32(opts.Height))
	if _, err := r.PrepareScene(cam); err != nil {
		return nil, err
	}
	enc := sr.Device().BeginEncoder()
	// Same order as the editor viewport: the shadow maps are recorded before the main pass samples them, and a `sky: color` scene clears to its sky color.
	r.RecordShadows(enc)
	pass := enc.BeginRenderPass(gpu.RenderPassDesc{
		ColorAttachments: []gpu.ColorAttachment{{LoadOp: gpu.LoadClear, StoreOp: gpu.StoreStore, ClearColor: r.ClearColor(core.RGB(0x000000))}},
		DepthStencil:     &gpu.DepthStencilAttachment{DepthLoadOp: gpu.LoadClear, DepthStoreOp: gpu.StoreDiscard, ClearDepth: 1},
	})
	if pass == nil {
		return nil, errors.New("scenemodel: failed to begin render pass")
	}
	r.DrawSky(pass)
	r.Draw(pass)
	pass.End()
	sr.Device().Submit(enc.Finish())
	sr.WaitIdle()
	if err := sr.LastError(); err != nil {
		return nil, err
	}
	src := sr.Image()
	out := image.NewRGBA(src.Bounds())
	copy(out.Pix, src.Pix)
	return built.ApplyScreenEffects(out)
}

// ApplyScreenEffects runs the scene's CPU screen-effect chain after tone mapping.
func (b *Built) ApplyScreenEffects(frame *image.RGBA) (*image.RGBA, error) {
	if b == nil || b.Environment.ScreenEffects == nil || b.Environment.ScreenEffects.Len() == 0 || frame == nil {
		return frame, nil
	}
	return b.Environment.ScreenEffects.Reference(frame, frame.Rect.Dx(), frame.Rect.Dy(), b.Environment.ScreenEffectUniforms)
}

// renderImageHDR is RenderImage through a PostTarget: the scene is recorded into a linear HDR target, then tone-mapped and graded into the RGBA8 software swapchain.
func renderImageHDR(built *Built, cam *scene3d.Camera, opts RenderImageOptions) (*image.RGBA, error) {
	// Unlit shading writes display colors, which a second tone map would distort.
	if opts.Shading != ShadingLit {
		return nil, fmt.Errorf("scenemodel: HDR rendering needs lit shading, not %s", opts.Shading)
	}
	sr := gpu.NewSoftwareRendererWithConfig(opts.Width, opts.Height, gpu.FormatRGBA8Unorm, gpu.FormatDepth24Plus, 1)
	defer sr.Close()
	dev := sr.Device()
	post, err := NewPostTarget(nil, dev, built, PostTargetOptions{Width: opts.Width, Height: opts.Height, SampleCount: opts.MSAA, TargetFormat: gpu.FormatRGBA8Unorm})
	if err != nil {
		return nil, err
	}
	defer post.Close()
	if got := post.SampleCount(); got != opts.MSAA {
		return nil, fmt.Errorf("scenemodel: HDR target uses %d samples per pixel, want %d", got, opts.MSAA)
	}
	r, err := NewRenderer(nil, dev, built, RendererOptions{ColorFormat: post.ColorFormat(), DepthFormat: post.DepthFormat(), SampleCount: opts.MSAA, LinearOutput: true})
	if err != nil {
		return nil, err
	}
	defer r.Close()
	if got := r.SampleCount(); got != opts.MSAA {
		return nil, fmt.Errorf("scenemodel: renderer uses %d samples per pixel, want %d", got, opts.MSAA)
	}
	r.SetViewport(float32(opts.Width), float32(opts.Height))
	if _, err := r.PrepareScene(cam); err != nil {
		return nil, err
	}
	enc := dev.BeginEncoder()
	r.RecordScene(enc, post.RenderPassDesc(r.ClearColor(core.RGB(0x000000))))
	pass := enc.BeginRenderPass(gpu.RenderPassDesc{ColorAttachments: []gpu.ColorAttachment{{LoadOp: gpu.LoadClear, StoreOp: gpu.StoreStore}}})
	if pass == nil {
		return nil, errors.New("scenemodel: failed to begin render pass")
	}
	if err := post.Resolve(pass); err != nil {
		pass.End()
		return nil, err
	}
	pass.End()
	dev.Submit(enc.Finish())
	sr.WaitIdle()
	if err := sr.LastError(); err != nil {
		return nil, err
	}
	src := sr.Image()
	out := image.NewRGBA(src.Bounds())
	copy(out.Pix, src.Pix)
	// Resolve wrote tone-mapped sRGB into the swapchain, so the screen effects see the same display-referred frame as on the LDR path.
	return built.ApplyScreenEffects(out)
}
