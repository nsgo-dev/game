package gamecli

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeCaptureFile writes data to dir/rel, creating its directory.
func writeCaptureFile(t *testing.T, dir, rel string, data []byte) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// capturePNG returns a blank PNG of w by h pixels.
func capturePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestCaptureRendersPlanAndShotDeterministically(t *testing.T) {
	dir := t.TempDir()
	writeCaptureFile(t, dir, "store/capture.yaml", []byte("version: 1\nshots:\n  - name: title\n    scene: title.scene.yaml\n    output: title\n    sizes:\n      - width: 16\n        height: 8\n  - name: play\n    scene: play.scene.yaml\n    frame: 4\n    output: play\n    sizes:\n      - width: 16\n        height: 8\n"))
	writeCaptureFile(t, dir, "title.scene.yaml", []byte("version: 1\nname: Title\nvirtualWidth: 16\nvirtualHeight: 8\nbackgroundColor: '#112233'\n"))
	writeCaptureFile(t, dir, "play.scene.yaml", []byte("version: 1\nname: Play\nvirtualWidth: 16\nvirtualHeight: 8\nbackgroundColor: '#334455'\n"))

	// -shot renders only the named shot.
	a, stdout, stderr := newTestApp(t)
	if code := run([]string{"capture", "-shot", "title", dir}, a); code != 0 {
		t.Fatalf("capture -shot title exited %d; stderr:\n%s", code, stderr)
	}
	if !strings.Contains(stdout.String(), "rendered 1 image") {
		t.Errorf("stdout = %q, want 1 rendered image", stdout)
	}
	if _, err := os.Stat(filepath.Join(dir, "store/media/title-16x8.png")); err != nil {
		t.Fatalf("title image not rendered: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "store/media/play-16x8.png")); !os.IsNotExist(err) {
		t.Fatalf("play image should not exist when only -shot title ran")
	}

	// -check fails for the whole plan because play is still missing, and passes for title.
	a, _, stderr = newTestApp(t)
	if code := run([]string{"capture", "-check", dir}, a); code != 1 || !strings.Contains(stderr.String(), "play-16x8.png") {
		t.Fatalf("capture -check with missing image exited %d; stderr:\n%s", code, stderr)
	}
	a, stdout, stderr = newTestApp(t)
	if code := run([]string{"capture", "-check", "-shot", "title", dir}, a); code != 0 || !strings.Contains(stdout.String(), "1 image matches") {
		t.Fatalf("capture -check -shot title exited %d; stdout=%q stderr=%q", code, stdout, stderr)
	}

	// Render full plan twice and verify byte-identical PNGs.
	out1 := filepath.Join(t.TempDir(), "run1")
	out2 := filepath.Join(t.TempDir(), "run2")
	for _, out := range []string{out1, out2} {
		a, stdout, stderr = newTestApp(t)
		if code := run([]string{"capture", "-out", out, dir}, a); code != 0 {
			t.Fatalf("capture -out %s exited %d; stderr:\n%s", out, code, stderr)
		}
		if !strings.Contains(stdout.String(), "rendered 2 images") {
			t.Errorf("stdout = %q, want 2 rendered images", stdout)
		}
	}
	for _, name := range []string{"title-16x8.png", "play-16x8.png"} {
		b1, err := os.ReadFile(filepath.Join(out1, name))
		if err != nil {
			t.Fatal(err)
		}
		b2, err := os.ReadFile(filepath.Join(out2, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(b1, b2) {
			t.Fatalf("%s differed between two runs", name)
		}
	}

	// Unknown shot and missing plan fail with clear errors.
	a, _, stderr = newTestApp(t)
	if code := run([]string{"capture", "-shot", "credits", dir}, a); code != 1 || !strings.Contains(stderr.String(), `shot "credits" not found`) {
		t.Errorf("capture -shot credits exited %d; stderr:\n%s", code, stderr)
	}
	a, _, stderr = newTestApp(t)
	if code := run([]string{"capture", t.TempDir()}, a); code != 1 || !strings.Contains(stderr.String(), "does not exist") {
		t.Errorf("capture without a plan exited %d; stderr:\n%s", code, stderr)
	}
}

func TestCaptureCheckRejectsWrongSize(t *testing.T) {
	dir := t.TempDir()
	writeCaptureFile(t, dir, "store/capture.yaml", []byte("version: 1\nshots:\n  - name: title\n    scene: title.scene.yaml\n    output: title\n    sizes:\n      - width: 8\n        height: 4\n"))
	writeCaptureFile(t, dir, "title.scene.yaml", []byte("version: 1\nname: Title\n"))
	writeCaptureFile(t, dir, "store/media/title-8x4.png", capturePNG(t, 4, 8))

	a, _, stderr := newTestApp(t)
	if code := run([]string{"capture", "-check", dir}, a); code != 1 || !strings.Contains(stderr.String(), "4x8, want 8x4") {
		t.Fatalf("capture -check wrong size exited %d; stderr:\n%s", code, stderr)
	}
}
