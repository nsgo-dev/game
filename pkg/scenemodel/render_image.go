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

// RenderImageOptions configures RenderImage and NewImageRenderer.
type RenderImageOptions struct {
	Width, Height int
	CameraID      string
	Shading       Shading
	MSAA          int
}

// ImageRenderer renders one already-built scene repeatedly into software images.
// It owns the software device and scene renderer, so callers rendering a frame
// sequence can reuse GPU resources while changing node poses between frames.
type ImageRenderer struct {
	sr       *gpu.SoftwareRenderer
	renderer *Renderer
	built    *Built
	width    int
	height   int
	cameraID string
}

// NewImageRenderer creates a reusable software renderer for built.
func NewImageRenderer(built *Built, opts RenderImageOptions) (*ImageRenderer, error) {
	if built == nil {
		return nil, errors.New("scenemodel: nil built scene")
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
	sr := gpu.NewSoftwareRendererWithConfig(opts.Width, opts.Height, gpu.FormatRGBA8Unorm, gpu.FormatDepth24Plus, opts.MSAA)
	r, err := NewRenderer(nil, sr.Device(), built, RendererOptions{ColorFormat: gpu.FormatRGBA8Unorm, DepthFormat: gpu.FormatDepth24Plus, SampleCount: opts.MSAA})
	if err != nil {
		sr.Close()
		return nil, err
	}
	if got := r.SampleCount(); got != opts.MSAA {
		r.Close()
		sr.Close()
		return nil, fmt.Errorf("scenemodel: renderer uses %d samples per pixel, want %d", got, opts.MSAA)
	}
	if err := r.SetShading(opts.Shading); err != nil {
		r.Close()
		sr.Close()
		return nil, err
	}
	r.SetViewport(float32(opts.Width), float32(opts.Height))
	return &ImageRenderer{sr: sr, renderer: r, built: built, width: opts.Width, height: opts.Height, cameraID: opts.CameraID}, nil
}

// Close releases the software device and renderer.
func (ir *ImageRenderer) Close() {
	if ir == nil {
		return
	}
	if ir.renderer != nil {
		ir.renderer.Close()
		ir.renderer = nil
	}
	if ir.sr != nil {
		ir.sr.Close()
		ir.sr = nil
	}
}

func (ir *ImageRenderer) camera(cameraID string) (*scene3d.Camera, error) {
	if cameraID != "" {
		for _, c := range ir.built.Cameras {
			if c != nil && c.Object == cameraID {
				return c.SceneCamera(float32(ir.width) / float32(ir.height)), nil
			}
		}
		return nil, errors.New("scenemodel: camera not found: " + cameraID)
	}
	cam, ok := ir.built.ActiveCamera(float32(ir.width) / float32(ir.height))
	if !ok {
		return nil, errors.New("scenemodel: scene has no active camera")
	}
	return cam, nil
}

// Render renders the current built scene pose. A non-empty cameraID overrides
// the camera selected when the renderer was created.
func (ir *ImageRenderer) Render(cameraID string) (*image.RGBA, error) {
	if ir == nil || ir.renderer == nil || ir.sr == nil {
		return nil, errors.New("scenemodel: image renderer is closed")
	}
	if cameraID == "" {
		cameraID = ir.cameraID
	}
	cam, err := ir.camera(cameraID)
	if err != nil {
		return nil, err
	}
	if _, err := ir.renderer.PrepareScene(cam); err != nil {
		return nil, err
	}
	enc := ir.sr.Device().BeginEncoder()
	ir.renderer.RecordShadows(enc)
	pass := enc.BeginRenderPass(gpu.RenderPassDesc{
		ColorAttachments: []gpu.ColorAttachment{{LoadOp: gpu.LoadClear, StoreOp: gpu.StoreStore, ClearColor: ir.renderer.ClearColor(core.RGB(0x000000))}},
		DepthStencil:     &gpu.DepthStencilAttachment{DepthLoadOp: gpu.LoadClear, DepthStoreOp: gpu.StoreDiscard, ClearDepth: 1},
	})
	if pass == nil {
		return nil, errors.New("scenemodel: failed to begin render pass")
	}
	ir.renderer.DrawSky(pass)
	ir.renderer.Draw(pass)
	pass.End()
	ir.sr.Device().Submit(enc.Finish())
	ir.sr.WaitIdle()
	if err := ir.sr.LastError(); err != nil {
		return nil, err
	}
	src := ir.sr.Image()
	out := image.NewRGBA(src.Bounds())
	copy(out.Pix, src.Pix)
	return out, nil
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
	scene := scene3d.NewScene()
	built, err := Build(doc, scene.Root(), assets)
	if err != nil {
		return nil, err
	}
	ir, err := NewImageRenderer(built, opts)
	if err != nil {
		return nil, err
	}
	defer ir.Close()
	return ir.Render("")
}
