package assetcheck_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/game/pkg/tooling/assetcheck"
)

func TestCheckSceneParticles(t *testing.T) {
	atlasJSON := `{"frames":{"spark":{"frame":{"x":0,"y":0,"w":4,"h":4},"sourceSize":{"w":4,"h":4}}},"meta":{"image":"fx.png","size":{"w":4,"h":4}}}`
	imgBytes := pngBytes(t, 4, 4)

	validFS := fstest.MapFS{
		"fx.png":  &fstest.MapFile{Data: imgBytes},
		"fx.json": &fstest.MapFile{Data: []byte(atlasJSON)},
		"fx/fire.particles.yaml": &fstest.MapFile{Data: []byte(`version: 1
space: world
shape:
  kind: point
rate: 20
frameNames:
  - spark
`)},
		"scenes/level.scene.yaml": &fstest.MapFile{Data: []byte(`version: 2
layers:
  - name: fx
    objects:
      - id: torch
        particles:
          file: fx/fire.particles.yaml
          atlas: fx
`)},
	}
	rep, err := assetcheck.Check(validFS)
	if err != nil {
		t.Fatalf("Check(valid): %v", err)
	}
	if !rep.OK() {
		t.Fatalf("expected no problems for valid particles scene, got: %v", rep.Problems)
	}

	// Missing frame in atlas is reported.
	badFrameFS := fstest.MapFS{
		"fx.png":  &fstest.MapFile{Data: imgBytes},
		"fx.json": &fstest.MapFile{Data: []byte(atlasJSON)},
		"fx/fire.particles.yaml": &fstest.MapFile{Data: []byte(`version: 1
rate: 20
frameNames:
  - nonexistent
`)},
		"scenes/level.scene.yaml": &fstest.MapFile{Data: []byte(`version: 2
layers:
  - name: fx
    objects:
      - id: torch
        particles:
          file: fx/fire.particles.yaml
          atlas: fx
`)},
	}
	rep, err = assetcheck.Check(badFrameFS)
	if err != nil {
		t.Fatalf("Check(badFrame): %v", err)
	}
	if rep.OK() || !strings.Contains(rep.Problems[0].Message, "nonexistent") {
		t.Fatalf("expected problem naming nonexistent frame, got: %v", rep.Problems)
	}

	// Invalid emitter YAML is reported against the emitter file.
	badYAMLFS := fstest.MapFS{
		"fx/broken.particles.yaml": &fstest.MapFile{Data: []byte("version: 99\n")},
		"scenes/level.scene.yaml": &fstest.MapFile{Data: []byte(`version: 2
layers:
  - name: fx
    objects:
      - id: torch
        particles:
          file: fx/broken.particles.yaml
`)},
	}
	rep, err = assetcheck.Check(badYAMLFS)
	if err != nil {
		t.Fatalf("Check(badYAML): %v", err)
	}
	if rep.OK() || rep.Problems[0].File != "fx/broken.particles.yaml" {
		t.Fatalf("expected problem on fx/broken.particles.yaml, got: %v", rep.Problems)
	}
}

func TestCheckSceneParticleEffects(t *testing.T) {
	effectYAML := `version: 1
emitters:
  - config:
      space: world
      rate: {param: rate}
      frameNames:
        - spark
params:
  rate:
    type: float
    float: 20
`
	sceneYAML := `version: 2
layers:
  - name: fx
    objects:
      - id: blast
        particles:
          effect: fx/explosion.effect.yaml
          atlas: fx
          params:
            rate: 40
`
	atlasJSON := `{"frames":{"spark":{"frame":{"x":0,"y":0,"w":4,"h":4},"sourceSize":{"w":4,"h":4}}},"meta":{"image":"fx.png","size":{"w":4,"h":4}}}`
	imgBytes := pngBytes(t, 4, 4)
	validFS := fstest.MapFS{
		"fx.png":                   &fstest.MapFile{Data: imgBytes},
		"fx.json":                  &fstest.MapFile{Data: []byte(atlasJSON)},
		"fx/explosion.effect.yaml": &fstest.MapFile{Data: []byte(effectYAML)},
		"scenes/level.scene.yaml":  &fstest.MapFile{Data: []byte(sceneYAML)},
	}
	rep, err := assetcheck.Check(validFS)
	if err != nil {
		t.Fatalf("Check(valid effect): %v", err)
	}
	if !rep.OK() {
		t.Fatalf("expected no problems for a valid effect scene, got: %v", rep.Problems)
	}

	// A binding to an undeclared param is refused by game check on the effect file.
	badBindingFS := fstest.MapFS{
		"fx/explosion.effect.yaml": &fstest.MapFile{Data: []byte(`version: 1
emitters:
  - config:
      rate: {param: missing}
params:
  rate:
    type: float
    float: 20
`)},
		"scenes/level.scene.yaml": &fstest.MapFile{Data: []byte(sceneYAML)},
	}
	rep, err = assetcheck.Check(badBindingFS)
	if err != nil {
		t.Fatalf("Check(bad binding): %v", err)
	}
	if rep.OK() || rep.Problems[0].File != "fx/explosion.effect.yaml" || !strings.Contains(rep.Problems[0].Message, "unknown param") {
		t.Fatalf("expected an unknown param problem on the effect file, got: %v", rep.Problems)
	}

	// A scene param naming no declared param is reported against the scene.
	badParamFS := fstest.MapFS{
		"fx/explosion.effect.yaml": &fstest.MapFile{Data: []byte(effectYAML)},
		"scenes/level.scene.yaml": &fstest.MapFile{Data: []byte(`version: 2
layers:
  - name: fx
    objects:
      - id: blast
        particles:
          effect: fx/explosion.effect.yaml
          params:
            missing: 3
`)},
	}
	rep, err = assetcheck.Check(badParamFS)
	if err != nil {
		t.Fatalf("Check(bad param): %v", err)
	}
	if rep.OK() || rep.Problems[0].File != "scenes/level.scene.yaml" || !strings.Contains(rep.Problems[0].Message, "unknown param") {
		t.Fatalf("expected an unknown param problem on the scene, got: %v", rep.Problems)
	}

	// A file-backed emitter the effect names must exist.
	missingEmitterFS := fstest.MapFS{
		"fx/explosion.effect.yaml": &fstest.MapFile{Data: []byte("version: 1\nemitters:\n  - file: fx/sparks.particles.yaml\n")},
		"scenes/level.scene.yaml":  &fstest.MapFile{Data: []byte(sceneYAML)},
	}
	rep, err = assetcheck.Check(missingEmitterFS)
	if err != nil {
		t.Fatalf("Check(missing emitter): %v", err)
	}
	if rep.OK() || rep.Problems[0].File != "fx/explosion.effect.yaml" || !strings.Contains(rep.Problems[0].Message, "sparks") {
		t.Fatalf("expected a missing emitter problem on the effect file, got: %v", rep.Problems)
	}

	// A file-backed 2D or 3D emitter with broken YAML is reported even when the scene sets no atlas.
	brokenBackedFS := fstest.MapFS{
		"fx/broken2d.particles.yaml": &fstest.MapFile{Data: []byte("version: 99\n")},
		"fx/broken3d.particles.yaml": &fstest.MapFile{Data: []byte("version: 99\n")},
		"fx/explosion.effect.yaml": &fstest.MapFile{Data: []byte(`version: 1
emitters:
  - file: fx/broken2d.particles.yaml
emitters3d:
  - file: fx/broken3d.particles.yaml
`)},
		"scenes/level.scene.yaml": &fstest.MapFile{Data: []byte(`version: 2
layers:
  - name: fx
    objects:
      - id: blast
        particles:
          effect: fx/explosion.effect.yaml
`)},
	}
	rep, err = assetcheck.Check(brokenBackedFS)
	if err != nil {
		t.Fatalf("Check(broken backed): %v", err)
	}
	var saw2D, saw3D bool
	for _, pr := range rep.Problems {
		if pr.File == "fx/broken2d.particles.yaml" {
			saw2D = true
		}
		if pr.File == "fx/broken3d.particles.yaml" {
			saw3D = true
		}
	}
	if !saw2D || !saw3D {
		t.Fatalf("expected problems on both broken2d and broken3d files, got: %v", rep.Problems)
	}
}
