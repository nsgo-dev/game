package storecapture_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/replay"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/tooling/storecapture"
)

// gallerySceneYAML is a scene with one sprite over its background, so its frames are never blank.
const gallerySceneYAML = `version: 1
name: Arena
virtualWidth: 320
virtualHeight: 180
backgroundColor: '#1b263b'
layers:
  - name: actors
    space: world
    objects:
      - id: hero
        name: Hero
        x: 40
        "y": 90
        sprite:
          atlas: actors
          frame: hero
`

// emptySceneYAML is a scene with nothing but its background.
const emptySceneYAML = "version: 1\nname: Empty\nvirtualWidth: 320\nvirtualHeight: 180\nbackgroundColor: '#1b263b'\n"

func galleryPlan(t *testing.T, shot string) storecapture.Plan {
	t.Helper()
	p, err := storecapture.Decode([]byte("version: 1\nshots:\n" + shot))
	if err != nil {
		t.Fatal(err)
	}
	return *p
}

func TestGalleryShotSizes(t *testing.T) {
	for _, size := range []string{"preset: minigame_share", "width: 720\n        height: 1280"} {
		if _, err := storecapture.Decode([]byte("version: 1\nshots:\n  - name: gallery\n    scene: s.scene.yaml\n    output: cover\n    sizes:\n      - " + size + "\n")); err != nil {
			t.Errorf("gallery shot with %q: %v", size, err)
		}
	}
	refused := map[string]string{
		"two sizes":        "      - preset: minigame_share\n      - preset: itch_cover\n",
		"store size":       "      - preset: google_play\n",
		"wrong portrait":   "      - width: 1080\n        height: 1920\n",
		"half the gallery": "      - width: 640\n        height: 360\n",
	}
	for name, sizes := range refused {
		_, err := storecapture.Decode([]byte("version: 1\nshots:\n  - name: gallery\n    scene: s.scene.yaml\n    output: cover\n    sizes:\n" + sizes))
		if err == nil || !strings.Contains(err.Error(), "gallery") {
			t.Errorf("%s: Decode = %v, want a gallery size error", name, err)
		}
	}
	// Other shots keep any size.
	if _, err := storecapture.Decode([]byte("version: 1\nshots:\n  - name: title\n    scene: s.scene.yaml\n    output: cover\n    sizes:\n      - width: 640\n        height: 360\n      - preset: itch_cover\n")); err != nil {
		t.Errorf("non-gallery shot: %v", err)
	}
}

func TestRenderGalleryShot(t *testing.T) {
	project := t.TempDir()
	writeFile(t, project, "scenes/arena.scene.yaml", []byte(gallerySceneYAML))
	plan := galleryPlan(t, "  - name: gallery\n    scene: scenes/arena.scene.yaml\n    frame: 10\n    output: cover\n    sizes:\n      - preset: minigame_share\n")
	out := filepath.Join(t.TempDir(), "media")
	if err := storecapture.Render(context.Background(), plan, out,
		storecapture.WithProjectDir(project),
		storecapture.WithAssets(sceneformat.AtlasMap{"actors": makeTestAtlas(t)}),
	); err != nil {
		t.Fatalf("Render: %v", err)
	}
	if err := storecapture.Check(plan, project, out); err != nil {
		t.Fatalf("Check: %v", err)
	}
}

func TestRenderRefusesABlankGalleryFrame(t *testing.T) {
	project := t.TempDir()
	writeFile(t, project, "scenes/empty.scene.yaml", []byte(emptySceneYAML))
	out := filepath.Join(t.TempDir(), "media")
	gallery := galleryPlan(t, "  - name: gallery\n    scene: scenes/empty.scene.yaml\n    frame: 3\n    output: cover\n    sizes:\n      - preset: minigame_share\n")
	err := storecapture.Render(context.Background(), gallery, out, storecapture.WithProjectDir(project))
	if err == nil || !strings.Contains(err.Error(), "blank") || !strings.Contains(err.Error(), "frame 3") {
		t.Fatalf("Render(blank gallery) = %v, want a blank frame 3 error", err)
	}
	// A store shot of the same scene is not held to the gallery rules.
	store := galleryPlan(t, "  - name: title\n    scene: scenes/empty.scene.yaml\n    output: cover\n    sizes:\n      - preset: minigame_share\n")
	if err := storecapture.Render(context.Background(), store, out, storecapture.WithProjectDir(project)); err != nil {
		t.Fatalf("Render(blank store shot) = %v", err)
	}
}

func TestCheckRefusesABlankGalleryImage(t *testing.T) {
	project := t.TempDir()
	writeFile(t, project, "scenes/arena.scene.yaml", []byte(gallerySceneYAML))
	media := t.TempDir()
	writeFile(t, media, "cover-1280x720.png", pngOf(t, 1280, 720))
	plan := galleryPlan(t, "  - name: gallery\n    scene: scenes/arena.scene.yaml\n    output: cover\n    sizes:\n      - preset: minigame_share\n")
	err := storecapture.Check(plan, project, media)
	if err == nil || !strings.Contains(err.Error(), "blank") {
		t.Fatalf("Check = %v, want a blank image error", err)
	}
}

func TestRenderRefusesAFrameAfterTheRecordingEnds(t *testing.T) {
	project := t.TempDir()
	writeFile(t, project, "scenes/arena.scene.yaml", []byte(gallerySceneYAML))
	rec := &replay.Recording{Version: replay.FormatVersion, Seed: 7, Rate: 60, TotalSteps: 30, Actions: []string{"right"}, Events: []replay.StepEvent{{Step: 0, Press: []int{0}}}}
	data, err := rec.Encode()
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, project, "recordings/run.replay.yaml", data)
	assets := storecapture.WithAssets(sceneformat.AtlasMap{"actors": makeTestAtlas(t)})
	out := filepath.Join(t.TempDir(), "media")

	late := galleryPlan(t, "  - name: gallery\n    scene: scenes/arena.scene.yaml\n    recording: recordings/run.replay.yaml\n    frame: 31\n    output: cover\n    sizes:\n      - preset: minigame_share\n")
	err = storecapture.Render(context.Background(), late, out, storecapture.WithProjectDir(project), assets)
	if err == nil || !strings.Contains(err.Error(), "frame 31 is after the recording recordings/run.replay.yaml ends at step 30") {
		t.Fatalf("Render(frame 31) = %v, want the recording's end named", err)
	}
	last := galleryPlan(t, "  - name: gallery\n    scene: scenes/arena.scene.yaml\n    recording: recordings/run.replay.yaml\n    frame: 30\n    output: cover\n    sizes:\n      - preset: minigame_share\n")
	if err := storecapture.Render(context.Background(), last, out, storecapture.WithProjectDir(project), assets); err != nil {
		t.Fatalf("Render(frame 30) = %v", err)
	}
}

func TestRenderRefusesAFrameAfterTheRunEnds(t *testing.T) {
	project := t.TempDir()
	writeFile(t, project, "scenes/arena.scene.yaml", []byte(gallerySceneYAML))
	plan := galleryPlan(t, "  - name: gallery\n    scene: scenes/arena.scene.yaml\n    frame: 20\n    output: cover\n    sizes:\n      - preset: minigame_share\n")
	gameOver := func(_ storecapture.Shot, step int, _ time.Duration, _ *sceneformat.BuiltScene, _ replay.ActionSource) error {
		if step == 12 {
			return fmt.Errorf("player hit an obstacle: %w", storecapture.ErrRunEnded)
		}
		return nil
	}
	err := storecapture.Render(context.Background(), plan, filepath.Join(t.TempDir(), "media"),
		storecapture.WithProjectDir(project),
		storecapture.WithAssets(sceneformat.AtlasMap{"actors": makeTestAtlas(t)}),
		storecapture.WithStepFunc(gameOver),
	)
	if !errors.Is(err, storecapture.ErrRunEnded) || !strings.Contains(err.Error(), "the run ended at step 12, before frame 20") {
		t.Fatalf("Render = %v, want the run ended at step 12, before frame 20", err)
	}
}

func TestCheckGalleryPNG(t *testing.T) {
	drawn := image.NewNRGBA(image.Rect(0, 0, 720, 1280))
	drawn.SetNRGBA(10, 10, color.NRGBA{R: 255, A: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, drawn); err != nil {
		t.Fatal(err)
	}
	if err := storecapture.CheckGalleryPNG(b.Bytes(), "cover.png"); err != nil {
		t.Errorf("CheckGalleryPNG(portrait with a pixel drawn) = %v", err)
	}
	for name, data := range map[string][]byte{
		"blank":      pngOf(t, 1280, 720),
		"wrong size": pngOf(t, 1920, 1080),
		"not a PNG":  []byte("GIF89a"),
	} {
		if err := storecapture.CheckGalleryPNG(data, "cover.png"); err == nil {
			t.Errorf("CheckGalleryPNG(%s) = nil, want an error", name)
		}
	}
}

func TestRenderSceneless(t *testing.T) {
	plan := galleryPlan(t, "  - name: gallery\n    frame: 5\n    output: cover\n    sizes:\n      - preset: minigame_share\n")
	if plan.Shots[0].Scene != "" {
		t.Fatalf("scene = %q, want none", plan.Shots[0].Scene)
	}
	encoded, err := plan.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "scene") {
		t.Fatalf("a shot without a scene encodes one:\n%s", encoded)
	}
	project := t.TempDir()
	out := filepath.Join(t.TempDir(), "media")

	// Without WithCapture nothing can draw a shot that has no scene.
	err = storecapture.Render(context.Background(), plan, out, storecapture.WithProjectDir(project))
	if err == nil || !strings.Contains(err.Error(), "WithCapture") {
		t.Fatalf("Render(no scene, no capture) = %v, want WithCapture named", err)
	}

	steps := 0
	err = storecapture.Render(context.Background(), plan, out,
		storecapture.WithProjectDir(project),
		storecapture.WithStepFunc(func(_ storecapture.Shot, _ int, _ time.Duration, scene *sceneformat.BuiltScene, _ replay.ActionSource) error {
			if scene != nil {
				t.Errorf("step got a scene for a shot without one")
			}
			steps++
			return nil
		}),
		storecapture.WithCapture(func(_ context.Context, _ storecapture.Shot, size storecapture.Size, scene *sceneformat.BuiltScene, step int) ([]byte, error) {
			if scene != nil || step != 5 {
				return nil, fmt.Errorf("capture got scene %v at step %d, want none at step 5", scene, step)
			}
			img := image.NewNRGBA(image.Rect(0, 0, size.Width, size.Height))
			img.SetNRGBA(step, step, color.NRGBA{G: 255, A: 255})
			var b bytes.Buffer
			err := png.Encode(&b, img)
			return b.Bytes(), err
		}),
	)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if steps != 5 {
		t.Fatalf("stepped %d times, want 5", steps)
	}
	if err := storecapture.Check(plan, project, out); err != nil {
		t.Fatalf("Check: %v", err)
	}
}
