// Package storecapture is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package storecapture reads a store capture plan, the YAML file (store/capture.yaml by default) that says which scene, input recording and frame make each store screenshot and cover and at which store sizes, renders each shot deterministically through gamedebug.StartMovie, and checks the resulting PNGs against their target sizes and aspect ratios.
package storecapture

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"go.yaml.in/yaml/v3"
)

// Version is the plan format version this package reads and writes.
const Version = 1

// DefaultPlanPath is the default store capture plan path relative to a project root.
const DefaultPlanPath = "store/capture.yaml"

// DefaultMediaDir is the default media output directory relative to a project root.
const DefaultMediaDir = "store/media"

// GalleryShot is the name of the shot that captures a project template's gallery cover. It is held to the gallery rules: exactly one size, GalleryLandscape or GalleryPortrait, and a frame that is not blank.
const GalleryShot = "gallery"

// GalleryLandscape and GalleryPortrait are the sizes a gallery cover may have: 1280x720 for a landscape template, or one laid out for any orientation, and 720x1280 for a portrait one.
var (
	GalleryLandscape = Size{Width: 1280, Height: 720}
	GalleryPortrait  = Size{Width: 720, Height: 1280}
)

// Size is an image's pixel dimensions.
type Size struct {
	Width  int
	Height int
}

// Target is one size a shot is wanted at: a named preset, or an explicit width and height, never both.
type Target struct {
	// Preset names one of Presets.
	Preset string `yaml:"preset,omitempty"`
	// Width and Height are an explicit size in pixels.
	Width  int `yaml:"width,omitempty"`
	Height int `yaml:"height,omitempty"`
}

// Shot is one store image: what to capture and the sizes to deliver it at.
type Shot struct {
	// Name identifies the shot, unique within the plan.
	Name string `yaml:"name"`
	// Scene is the scene file to capture, relative to the project, in slash form. A shot without one is drawn by the game's own code: Render needs WithCapture for it, as capturetest.AssertGalleryCover passes.
	Scene string `yaml:"scene,omitempty"`
	// Recording is an optional .replay.yaml input recording played before the capture, relative to the project, in slash form.
	Recording string `yaml:"recording,omitempty"`
	// Frame is the fixed-step frame to capture; at most one of Frame and Time is set, and neither means the first frame.
	Frame *int `yaml:"frame,omitempty"`
	// Time is the fixed-step time in seconds to capture.
	Time *float64 `yaml:"time,omitempty"`
	// Output is the image name relative to the media directory, in slash form and without the size suffix: each target is written to <output>-<width>x<height>.png.
	Output string `yaml:"output"`
	// Sizes are the sizes the shot is delivered at.
	Sizes []Target `yaml:"sizes"`
}

// Plan is a store capture plan.
type Plan struct {
	// Version is the format version, always Version.
	Version int `yaml:"version"`
	// Shots are the plan's images in the order they are captured.
	Shots []Shot `yaml:"shots"`
}

// Image is one file a plan describes: a shot at one of its sizes.
type Image struct {
	// Shot is the shot's name.
	Shot string
	// Path is the file's path relative to the media directory, in slash form.
	Path string
	// Size is the size the file must have.
	Size Size
}

// presets are the named store sizes a target may use.
var presets = map[string]Size{
	// App Store iPhone 6.7" portrait screenshot, accepted for the 6.9" display slot.
	"app_store_iphone": {1290, 2796},
	// App Store iPad 13" portrait screenshot.
	"app_store_ipad": {2064, 2752},
	// Google Play 16:9 landscape phone screenshot.
	"google_play": {1920, 1080},
	// Google Play feature graphic.
	"google_play_feature": {1024, 500},
	// itch.io cover image.
	"itch_cover": {630, 500},
	// 16:9 mini game share image.
	"minigame_share": {1280, 720},
}

// Presets returns a copy of the named store sizes a target may use.
func Presets() map[string]Size {
	out := make(map[string]Size, len(presets))
	for k, v := range presets {
		out[k] = v
	}
	return out
}

// Resolve returns the target's size.
func (t Target) Resolve() (Size, error) {
	if t.Preset != "" {
		if t.Width != 0 || t.Height != 0 {
			return Size{}, fmt.Errorf("size preset %q also sets width or height", t.Preset)
		}
		s, ok := presets[t.Preset]
		if !ok {
			return Size{}, fmt.Errorf("unknown size preset %q", t.Preset)
		}
		return s, nil
	}
	if t.Width <= 0 || t.Height <= 0 {
		return Size{}, fmt.Errorf("size %dx%d must be a preset or a positive width and height", t.Width, t.Height)
	}
	return Size{t.Width, t.Height}, nil
}

// localPath reports whether p is a slash-separated path that stays inside the directory it is relative to.
func localPath(p string) bool {
	return p != "" && p != "." && !strings.ContainsAny(p, `\:`) && filepath.IsLocal(filepath.FromSlash(p)) && path.Clean(p) == p
}

// Validate reports the first problem with the plan as a *loaderr.Error naming its field: an unsupported version, no shots, or a shot with a missing or duplicate name, a scene (when set), recording or output outside the project, both a frame and a time, a negative capture point, no sizes or an invalid size, two images with the same file, or a GalleryShot with other than one size of GalleryLandscape or GalleryPortrait.
func (p *Plan) Validate() error {
	if p == nil {
		return loaderr.Errorf("", "provide a capture plan", "capture plan is nil")
	}
	if p.Version != Version {
		return &loaderr.Error{Field: "version", Problem: fmt.Sprintf("unsupported version %d", p.Version), Expected: fmt.Sprint(Version), Fix: fmt.Sprintf("set version to %d", Version)}
	}
	if len(p.Shots) == 0 {
		return loaderr.Errorf("shots", "list at least one shot", "plan has no shots")
	}
	names := map[string]bool{}
	files := map[string]string{}
	for i, s := range p.Shots {
		at := loaderr.Path("shots", i)
		if strings.TrimSpace(s.Name) == "" {
			return loaderr.Errorf(loaderr.Join(at, "name"), "give the shot a name", "name is required")
		}
		if names[s.Name] {
			return loaderr.Errorf(loaderr.Join(at, "name"), "give each shot a unique name", "duplicate shot %q", s.Name)
		}
		names[s.Name] = true
		if s.Scene != "" && !localPath(s.Scene) {
			return loaderr.Errorf(loaderr.Join(at, "scene"), "write the scene as a slash-separated path relative to the project, without ..", "scene %q is not a path inside the project", s.Scene)
		}
		if s.Recording != "" && (!localPath(s.Recording) || !strings.HasSuffix(s.Recording, ".replay.yaml")) {
			return loaderr.Errorf(loaderr.Join(at, "recording"), "name a .replay.yaml file by its slash-separated path relative to the project", "recording %q is not a .replay.yaml file inside the project", s.Recording)
		}
		if s.Frame != nil && s.Time != nil {
			return loaderr.Errorf(loaderr.Join(at, "time"), "keep either frame or time", "shot %q sets both frame and time", s.Name)
		}
		if s.Frame != nil && *s.Frame < 0 {
			return loaderr.Errorf(loaderr.Join(at, "frame"), "set frame to 0 or more", "frame %d is negative", *s.Frame)
		}
		if s.Time != nil && (*s.Time < 0 || math.IsNaN(*s.Time) || math.IsInf(*s.Time, 0)) {
			return loaderr.Errorf(loaderr.Join(at, "time"), "set time to a non-negative number of seconds", "time %v is invalid", *s.Time)
		}
		if !localPath(s.Output) {
			return loaderr.Errorf(loaderr.Join(at, "output"), "write the output as a slash-separated path relative to the media directory, without ..", "output %q is not a path inside the media directory", s.Output)
		}
		if len(s.Sizes) == 0 {
			return loaderr.Errorf(loaderr.Join(at, "sizes"), "list at least one size", "shot %q has no sizes", s.Name)
		}
		if s.Name == GalleryShot && len(s.Sizes) != 1 {
			return loaderr.Errorf(loaderr.Join(at, "sizes"), "give the gallery shot one size: 1280x720, or 720x1280 for a portrait template", "gallery shot has %d sizes", len(s.Sizes))
		}
		for j, t := range s.Sizes {
			size, err := t.Resolve()
			if err != nil {
				return loaderr.Errorf(loaderr.Join(at, "sizes", j), "use one preset or a positive width and height", "%v", err)
			}
			if s.Name == GalleryShot && size != GalleryLandscape && size != GalleryPortrait {
				return loaderr.Errorf(loaderr.Join(at, "sizes", j), "give the gallery shot 1280x720, or 720x1280 for a portrait template", "gallery shot size %dx%d is not a gallery size", size.Width, size.Height)
			}
			file := imagePath(s.Output, size)
			if other, ok := files[file]; ok {
				return loaderr.Errorf(loaderr.Join(at, "sizes", j), "give the shots different outputs or sizes", "shots %q and %q both write %s", other, s.Name, file)
			}
			files[file] = s.Name
		}
	}
	return nil
}

// imagePath is the file a shot's output is written to at size.
func imagePath(output string, size Size) string {
	return fmt.Sprintf("%s-%dx%d.png", output, size.Width, size.Height)
}

// Images returns the files the plan describes, shot by shot in plan order and each shot's sizes in order. The plan must be valid.
func (p *Plan) Images() []Image {
	var out []Image
	for _, s := range p.Shots {
		for _, t := range s.Sizes {
			size, _ := t.Resolve()
			out = append(out, Image{Shot: s.Name, Path: imagePath(s.Output, size), Size: size})
		}
	}
	return out
}

// Decode parses and validates a plan, refusing unknown fields and more than one YAML document. Its errors are *loaderr.Error values naming the line and field.
func Decode(data []byte) (*Plan, error) {
	var p Plan
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&p); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, loaderr.Locate(loaderr.Errorf("", "write a versioned capture plan", "capture plan is empty"), "", data, "")
		}
		return nil, loaderr.Locate(fmt.Errorf("storecapture: decode: %w", err), "", data, "check the YAML syntax and field names of the capture plan")
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, loaderr.Locate(loaderr.Errorf("", "keep one YAML document per capture plan", "unexpected trailing YAML document"), "", data, "")
		}
		return nil, loaderr.Locate(fmt.Errorf("storecapture: decode: %w", err), "", data, "remove the YAML content after the plan")
	}
	if err := p.Validate(); err != nil {
		return nil, loaderr.Locate(err, "", data, "")
	}
	return &p, nil
}

// LoadFile reads and decodes the plan at path, naming the file in its errors.
func LoadFile(path string) (*Plan, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	p, err := Decode(b)
	if err != nil {
		return nil, loaderr.WithFile(err, path)
	}
	return p, nil
}

// Encode validates the plan and returns it as YAML with two-space indentation and fields in a fixed order, so a decoded plan encodes back to the same bytes.
func (p *Plan) Encode() ([]byte, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(p); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// FilterShot returns a copy of p containing only the shot named name, or all shots when name is empty.
// It returns an error when name is non-empty and does not match any shot in p.
func (p Plan) FilterShot(name string) (Plan, error) {
	out := p
	out.Shots = slices.Clone(p.Shots)
	if name == "" {
		return out, nil
	}
	out.Shots = slices.DeleteFunc(out.Shots, func(s Shot) bool { return s.Name != name })
	if len(out.Shots) == 0 {
		return Plan{}, fmt.Errorf("shot %q not found in capture plan", name)
	}
	return out, nil
}

// ValidateCover reports whether size meets the 16:9 store cover minimum: at least 960x540 pixels and within 5% of a 16:9 aspect ratio.
func ValidateCover(size Size) error {
	if size.Width < 960 || size.Height < 540 {
		return fmt.Errorf("cover %dx%d is smaller than the minimum 960x540", size.Width, size.Height)
	}
	const targetAspect = 16.0 / 9.0
	gotAspect := float64(size.Width) / float64(size.Height)
	if math.Abs(gotAspect-targetAspect)/targetAspect > 0.05 {
		return fmt.Errorf("cover %dx%d aspect ratio %.3f is more than 5%% off 16:9", size.Width, size.Height, gotAspect)
	}
	return nil
}

// Check validates the plan and verifies its inputs and images: every shot's scene and recording exist under the project directory, every image exists under the media directory as a PNG of its target size, and the GalleryShot's image is not blank. It returns every problem found, joined, or nil.
func Check(p Plan, project, media string) error {
	if err := p.Validate(); err != nil {
		return err
	}
	var errs []error
	for _, s := range p.Shots {
		for _, in := range []string{s.Scene, s.Recording} {
			if in == "" {
				continue
			}
			if _, err := os.Stat(filepath.Join(project, filepath.FromSlash(in))); err != nil {
				errs = append(errs, fmt.Errorf("shot %q: %w", s.Name, err))
			}
		}
	}
	for _, img := range p.Images() {
		name := filepath.Join(media, filepath.FromSlash(img.Path))
		err := checkImage(name, img.Size)
		if err == nil && img.Shot == GalleryShot {
			var data []byte
			if data, err = os.ReadFile(name); err == nil {
				err = CheckGalleryPNG(data, name)
			}
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("shot %q: %w", img.Shot, err))
		}
	}
	return errors.Join(errs...)
}

// checkImage reports whether the file at name is a PNG of size.
func checkImage(name string, size Size) error {
	f, err := os.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	return checkPNGReader(f, name, size)
}

// CheckGalleryPNG reports whether data, named name in its errors, is a gallery cover: a PNG of GalleryLandscape or GalleryPortrait that is not blank.
func CheckGalleryPNG(data []byte, name string) error {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("%s: not a PNG: %w", name, err)
	}
	b := img.Bounds()
	if got := (Size{b.Dx(), b.Dy()}); got != GalleryLandscape && got != GalleryPortrait {
		return fmt.Errorf("%s is %dx%d, want a gallery cover of 1280x720, or 720x1280 for a portrait template", name, got.Width, got.Height)
	}
	return checkNotBlank(img, name)
}

// checkNotBlank reports an error when every pixel of img has the same color, as a frame captured before anything is drawn has.
func checkNotBlank(img image.Image, name string) error {
	b := img.Bounds()
	if b.Empty() {
		return fmt.Errorf("%s is empty", name)
	}
	first := color.NRGBA64Model.Convert(img.At(b.Min.X, b.Min.Y))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if color.NRGBA64Model.Convert(img.At(x, y)) != first {
				return nil
			}
		}
	}
	c := color.NRGBAModel.Convert(first).(color.NRGBA)
	return fmt.Errorf("%s is blank: every pixel is #%02x%02x%02x%02x", name, c.R, c.G, c.B, c.A)
}

func checkPNGBytes(data []byte, name string, size Size) error {
	return checkPNGReader(bytes.NewReader(data), name, size)
}

func checkPNGReader(r io.Reader, name string, size Size) error {
	cfg, err := png.DecodeConfig(r)
	if err != nil {
		return fmt.Errorf("%s: not a PNG: %w", name, err)
	}
	if cfg.Width != size.Width || cfg.Height != size.Height {
		gotAspect := float64(cfg.Width) / float64(max(cfg.Height, 1))
		wantAspect := float64(size.Width) / float64(max(size.Height, 1))
		if math.Abs(gotAspect-wantAspect)/wantAspect > 0.001 {
			return fmt.Errorf("%s is %dx%d, want %dx%d (aspect ratio %.3f vs %.3f)", name, cfg.Width, cfg.Height, size.Width, size.Height, gotAspect, wantAspect)
		}
		return fmt.Errorf("%s is %dx%d, want %dx%d", name, cfg.Width, cfg.Height, size.Width, size.Height)
	}
	return nil
}
