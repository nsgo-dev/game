package gamecli

import (
	"flag"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"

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
	shadingArg := fs.String("shading", "lit", "shading mode: lit, unlit, depth, normal or id")
	msaaArg := fs.Int("msaa", 1, "software renderer sample count")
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
		case "depth":
			shading = scenemodel.ShadingDepth
		case "normal":
			shading = scenemodel.ShadingNormal
		case "id":
			shading = scenemodel.ShadingObjectID
		default:
			return usagef("invalid shading %q, want lit, unlit, depth, normal or id", *shadingArg)
		}
		if *msaaArg != 1 && *msaaArg != 4 {
			return usagef("msaa must be 1 or 4")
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
		img, err := scenemodel.RenderImage(resolved, scenemodel.NewAssets(os.DirFS(dir)), scenemodel.RenderImageOptions{Width: width, Height: height, CameraID: *cameraArg, Shading: shading, MSAA: *msaaArg})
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
