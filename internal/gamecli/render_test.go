package gamecli

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const renderTestScene = `version: 4
name: Render
environment:
  sky:
    kind: color
    color: '#3366ff'
layers:
  - name: world
    objects:
      - id: sun
        rotX: -1.2
        light:
          kind: directional
          shadows: true
      - id: box
        "y": 0.5
        mesh: box
      - id: cam
        "y": 2
        posZ: 4
        rotX: -0.4
        camera:
          projection: perspective
          current: true
`

func writeRenderProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "scenes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "scenes", "level.scene.yaml"), []byte(renderTestScene), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestRenderWritesPNGAtRequestedSize(t *testing.T) {
	dir := writeRenderProject(t)
	a, stdout, stderr := newTestApp(t)
	if code := run([]string{"render", "-in", dir, "-out", "out/shot.png", "-size", "64x40", filepath.Join(dir, "scenes", "level.scene.yaml")}, a); code != 0 {
		t.Fatalf("render exit %d (stderr: %s)", code, stderr.String())
	}
	// A relative -out resolves against the -in project directory.
	out := filepath.Join(dir, "out", "shot.png")
	if !strings.Contains(stdout.String(), out+": 64x40") {
		t.Errorf("stdout = %q, want the output path and size", stdout.String())
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatalf("open rendered PNG: %v", err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode rendered PNG: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 64 || b.Dy() != 40 {
		t.Fatalf("PNG size = %dx%d, want 64x40", b.Dx(), b.Dy())
	}
	if r, g, b, _ := img.At(0, 0).RGBA(); r == 0 && g == 0 && b == 0 {
		t.Fatal("top-left pixel is black, want the scene's sky color")
	}
}

func TestRenderPathTraceWritesDeterministicPNG(t *testing.T) {
	dir := writeRenderProject(t)
	render := func(out, seed string) []byte {
		t.Helper()
		a, stdout, stderr := newTestApp(t)
		if code := run([]string{"render", "-in", dir, "-renderer", "pathtrace", "-spp", "2", "-seed", seed, "-out", out, "-size", "24x16", filepath.Join(dir, "scenes", "level.scene.yaml")}, a); code != 0 {
			t.Fatalf("render exit %d (stderr: %s)", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), ": 24x16") {
			t.Errorf("stdout = %q, want the output size", stdout.String())
		}
		data, err := os.ReadFile(filepath.Join(dir, out))
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("decode rendered PNG: %v", err)
		}
		if b := img.Bounds(); b.Dx() != 24 || b.Dy() != 16 {
			t.Fatalf("PNG size = %dx%d, want 24x16", b.Dx(), b.Dy())
		}
		return data
	}
	a := render("a.png", "3")
	if b := render("b.png", "3"); !bytes.Equal(a, b) {
		t.Fatal("two path-traced renders with the same seed differ")
	}
	if c := render("c.png", "4"); bytes.Equal(a, c) {
		t.Fatal("a different seed produced the same image")
	}
}

func TestRenderRejectsInvalidFlags(t *testing.T) {
	dir := writeRenderProject(t)
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"no scene", []string{"render", "-in", dir}, "expected one scene file"},
		{"size without x", []string{"render", "-in", dir, "-size", "64", "scenes/level.scene.yaml"}, "want WxH"},
		{"zero width", []string{"render", "-in", dir, "-size", "0x40", "scenes/level.scene.yaml"}, "invalid width"},
		{"bad height", []string{"render", "-in", dir, "-size", "64xabc", "scenes/level.scene.yaml"}, "invalid height"},
		{"bad shading", []string{"render", "-in", dir, "-shading", "wireframe", "scenes/level.scene.yaml"}, "invalid shading"},
		{"bad msaa", []string{"render", "-in", dir, "-msaa", "2", "scenes/level.scene.yaml"}, "msaa must be 1 or 4"},
		{"bad renderer", []string{"render", "-in", dir, "-renderer", "cycles", "scenes/level.scene.yaml"}, "invalid renderer"},
		{"pathtrace with msaa", []string{"render", "-in", dir, "-renderer", "pathtrace", "-msaa", "4", "scenes/level.scene.yaml"}, "-msaa does not apply to -renderer pathtrace"},
		{"pathtrace with shading", []string{"render", "-in", dir, "-renderer", "pathtrace", "-shading", "lit", "scenes/level.scene.yaml"}, "-shading does not apply to -renderer pathtrace"},
		{"spp with raster", []string{"render", "-in", dir, "-spp", "4", "scenes/level.scene.yaml"}, "-spp needs -renderer pathtrace"},
		{"zero spp", []string{"render", "-in", dir, "-renderer", "pathtrace", "-spp", "0", "scenes/level.scene.yaml"}, "spp must be within"},
		{"negative bounces", []string{"render", "-in", dir, "-renderer", "pathtrace", "-bounces", "-1", "scenes/level.scene.yaml"}, "bounces must be within"},
		{"zero seed", []string{"render", "-in", dir, "-renderer", "pathtrace", "-seed", "0", "scenes/level.scene.yaml"}, "seed must be positive"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _, stderr := newTestApp(t)
			if code := run(tc.args, a); code != 2 {
				t.Fatalf("render exit %d, want 2 (stderr: %s)", code, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("stderr = %q, want %q", stderr.String(), tc.want)
			}
		})
	}
}

func TestRenderUnknownCamera(t *testing.T) {
	dir := writeRenderProject(t)
	a, _, stderr := newTestApp(t)
	if code := run([]string{"render", "-in", dir, "-out", "x.png", "-camera", "missing", filepath.Join(dir, "scenes", "level.scene.yaml")}, a); code == 0 {
		t.Fatal("render with an unknown camera succeeded")
	}
	if !strings.Contains(stderr.String(), "camera not found: missing") {
		t.Fatalf("stderr = %q, want camera not found", stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "x.png")); !os.IsNotExist(err) {
		t.Fatalf("x.png stat err = %v, want not written", err)
	}
}
