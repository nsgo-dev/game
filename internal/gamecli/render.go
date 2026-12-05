package gamecli

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

var renderCommand = &command{
	name:     "render",
	args:     "<scene.yaml>",
	summary:  "Render a 3D scene file headlessly to a PNG",
	define:   defineRender,
	complete: map[string]completion{"": filePaths},
}

func defineRender(a *app, fs *flag.FlagSet) func() error {
	inArg := inFlag(fs, "", "project directory from which the scene's paths start")
	outArg := outFlag(fs, "render.png", "PNG file to write")
	sizeArg := fs.String("size", "1280x720", "output size in pixels as WxH")
	cameraArg := fs.String("camera", "", "camera object ID")
	shadingArg := fs.String("shading", "lit", "shading mode: lit or unlit")
	msaaArg := fs.Int("msaa", 1, "software renderer sample count")
	rendererArg := fs.String("renderer", "raster", "renderer: raster (software GPU) or pathtrace (experimental offline path tracer)")
	sppArg := fs.Int("spp", 64, "path tracer samples per pixel")
	bouncesArg := fs.Int("bounces", 3, "path tracer indirect bounces")
	seedArg := fs.Uint64("seed", 1, "path tracer random seed")
	return func() error {
		if fs.NArg() != 1 {
			return usagef("expected one scene file, got %d arguments", fs.NArg())
		}
		parts := strings.Split(strings.ToLower(strings.TrimSpace(*sizeArg)), "x")
		if len(parts) != 2 {
			return usagef("invalid size %q, want WxH", *sizeArg)
		}
		width, err := strconv.Atoi(parts[0])
		if err != nil || width <= 0 {
			return usagef("invalid width in size %q", *sizeArg)
		}
		height, err := strconv.Atoi(parts[1])
		if err != nil || height <= 0 {
			return usagef("invalid height in size %q", *sizeArg)
		}
		var shading scenemodel.Shading
		switch strings.ToLower(strings.TrimSpace(*shadingArg)) {
		case "lit":
		case "unlit":
			shading = scenemodel.ShadingUnlit
		default:
			return usagef("invalid shading %q, want lit or unlit", *shadingArg)
		}
		if *msaaArg != 1 && *msaaArg != 4 {
			return usagef("msaa must be 1 or 4")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		var pathtrace bool
		switch strings.ToLower(strings.TrimSpace(*rendererArg)) {
		case "raster":
			for _, name := range []string{"spp", "bounces", "seed"} {
				if set[name] {
					return usagef("-%s needs -renderer pathtrace", name)
				}
			}
		case "pathtrace":
			pathtrace = true
			for _, name := range []string{"msaa", "shading"} {
				if set[name] {
					return usagef("-%s does not apply to -renderer pathtrace", name)
				}
			}
			if *sppArg < 1 || *sppArg > lightbake.MaxCameraSamples {
				return usagef("spp must be within 1..%d", lightbake.MaxCameraSamples)
			}
			if *bouncesArg < 0 || *bouncesArg > lightbake.MaxCameraBounces {
				return usagef("bounces must be within 0..%d", lightbake.MaxCameraBounces)
			}
			if *seedArg == 0 {
				return usagef("seed must be positive")
			}
			if width > lightbake.MaxCameraImageSize || height > lightbake.MaxCameraImageSize {
				return usagef("size must be at most %dx%d with -renderer pathtrace", lightbake.MaxCameraImageSize, lightbake.MaxCameraImageSize)
			}
		default:
			return usagef("invalid renderer %q, want raster or pathtrace", *rendererArg)
		}
		dir, err := projectDir(*inArg)
		if err != nil {
			return err
		}
		rel, err := projectPath(dir, fs.Arg(0))
		if err != nil {
			return err
		}
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			return err
		}
		doc, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: rel})
		if err != nil {
			return err
		}
		resolved, err := sceneformat.Resolve(doc, sceneformat.FSScenes{FS: os.DirFS(dir)})
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		var img *image.RGBA
		if pathtrace {
			img, err = renderPathTraced(resolved, scenemodel.NewAssets(os.DirFS(dir)), *cameraArg, lightbake.CameraRenderOptions{Width: width, Height: height, Samples: *sppArg, Bounces: *bouncesArg, DirectOnly: *bouncesArg == 0, Seed: *seedArg})
		} else {
			img, err = scenemodel.RenderImage(resolved, scenemodel.NewAssets(os.DirFS(dir)), scenemodel.RenderImageOptions{Width: width, Height: height, CameraID: *cameraArg, Shading: shading, MSAA: *msaaArg})
		}
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		out := *outArg
		if !filepath.IsAbs(out) {
			out = filepath.Join(dir, out)
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		f, err := os.Create(out)
		if err != nil {
			return err
		}
		if err := png.Encode(f, img); err != nil {
			_ = f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
		fmt.Fprintf(a.stdout, "%s: %dx%d\n", out, width, height)
		return nil
	}
}

// renderPathTraced builds doc and path-traces the camera named cameraID, or the scene's active camera when it is empty, with lightbake.RenderCameraImage.
func renderPathTraced(doc *sceneformat.SceneDoc, assets scenemodel.ModelResolver, cameraID string, opts lightbake.CameraRenderOptions) (*image.RGBA, error) {
	built, err := scenemodel.Build(doc, scene3d.NewNode(""), assets)
	if err != nil {
		return nil, err
	}
	aspect := float32(opts.Width) / float32(opts.Height)
	var cam *scene3d.Camera
	if cameraID != "" {
		for _, c := range built.Cameras {
			if c != nil && c.Object == cameraID {
				cam = c.SceneCamera(aspect)
				break
			}
		}
		if cam == nil {
			return nil, errors.New("camera not found: " + cameraID)
		}
	} else {
		var ok bool
		if cam, ok = built.ActiveCamera(aspect); !ok {
			return nil, errors.New("scene has no active camera")
		}
	}
	return lightbake.RenderCameraImage(built, cam, opts)
}
