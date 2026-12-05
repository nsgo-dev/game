package cutscene_test

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/nsgo-dev/game/pkg/cutscene"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/particles"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

const sparks3DYAML = "version: 1\nrate: 400\nmaxParticles: 512\nlifetimeMin: 0.4s\nlifetimeMax: 0.8s\nspeedMin: 1.5\nspeedMax: 3\nspread: 60\nshape:\n  kind: sphere\n  radius: 0.05\ngravity:\n  y: -9.8\nseed: 7\n"

func particles3DFS() fstest.MapFS {
	return fstest.MapFS{"fx/sparks.particles3d.yaml": {Data: []byte(sparks3DYAML)}}
}

// anvilScene is a version 4 scene whose particle target sits under a translated, rotated parent.
func anvilScene(t *testing.T) *scenemodel.Built {
	t.Helper()
	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Layers: []sceneformat.LayerDoc{{Name: "world", Objects: []sceneformat.ObjectDoc{
			{ID: "base", X: 2, RotY: math.Pi / 2, Mesh: "box", Children: []sceneformat.ObjectDoc{
				{ID: "anvil", PosZ: 1, Mesh: "box"},
			}},
		}}},
	}
	built, err := scenemodel.Build(doc, scene3d.NewNode("root"), nil)
	if err != nil {
		t.Fatalf("scenemodel.Build: %v", err)
	}
	return built
}

func sparksCutscene(t *testing.T, clip string) cutscene.Cutscene {
	t.Helper()
	return mustParseCutscene(t, "version: 2\nkind: timeline\nlength: 2s\ntracks:\n  - id: fx\n    kind: control\n    clips:\n      - {start: 0.5s, duration: 1s, "+clip+"}\n")
}

func TestControlParticles3DPlacementAndLifecycle(t *testing.T) {
	built := anvilScene(t)
	var toggles []bool
	tl, err := cutscene.NewTimelinePlayer(sparksCutscene(t, "target: anvil, offset: [0, 0.3, 0], particles3d: fx/sparks.particles3d.yaml"), cutscene.TimelineTarget{
		Scene3D: &cutscene.Scene3DTarget{Built: built},
		FS:      particles3DFS(),
		OnControlParticles3D: func(_ cutscene.Clip, _ *particles.Emitter3D, active bool) {
			toggles = append(toggles, active)
		},
	})
	if err != nil {
		t.Fatalf("NewTimelinePlayer: %v", err)
	}
	tl.Seek(400 * time.Millisecond)
	if n := len(tl.ActiveParticleEmitters3D()); n != 0 {
		t.Fatalf("active emitters before the clip = %d, want 0", n)
	}
	tl.Seek(900 * time.Millisecond)
	ems := tl.ActiveParticleEmitters3D()
	if len(ems) != 1 {
		t.Fatalf("active emitters = %d, want 1", len(ems))
	}
	if len(tl.ActiveParticleEmitters()) != 0 {
		t.Fatal("a particles3d clip must not appear among the 2D emitters")
	}
	world := built.Objects["anvil"].WorldTransform()
	wantPos := world.TransformPoint(math3d.Vec3{Y: 0.3})
	if !ems[0].Position.ApproxEqual(wantPos, 1e-5) {
		t.Fatalf("emitter position = %v, want %v", ems[0].Position, wantPos)
	}
	// The rotated parent turns the anvil's local +Z offset into world +X, so the emitter is not at the parent's origin plus the raw offsets.
	if !wantPos.ApproxEqual(math3d.Vec3{X: 3, Y: 0.3}, 1e-4) {
		t.Fatalf("anvil world point = %v, want (3, 0.3, 0)", wantPos)
	}
	if !ems[0].Rotation.ApproxEqual(world.Rot, 1e-5) {
		t.Fatalf("emitter rotation = %v, want %v", ems[0].Rotation, world.Rot)
	}
	if ems[0].Count() == 0 {
		t.Fatal("expected live particles 0.4s into the clip")
	}
	tl.Seek(1600 * time.Millisecond)
	if n := len(tl.ActiveParticleEmitters3D()); n != 0 {
		t.Fatalf("active emitters after the clip = %d, want 0", n)
	}
	if !slices.Equal(toggles, []bool{true, false}) {
		t.Fatalf("OnControlParticles3D toggles = %v, want [true false]", toggles)
	}
}

func TestControlParticles3DSeekIsDeterministic(t *testing.T) {
	c := sparksCutscene(t, "target: anvil, particles3d: fx/sparks.particles3d.yaml")
	newPlayer := func() *cutscene.TimelinePlayer {
		tl, err := cutscene.NewTimelinePlayer(c, cutscene.TimelineTarget{Scene3D: &cutscene.Scene3DTarget{Built: anvilScene(t)}, FS: particles3DFS()})
		if err != nil {
			t.Fatalf("NewTimelinePlayer: %v", err)
		}
		return tl
	}
	at := 1234 * time.Millisecond
	fresh := newPlayer()
	fresh.Seek(at)
	want := fresh.ActiveParticleEmitters3D()[0].Particles()
	if len(want) == 0 {
		t.Fatal("expected live particles")
	}
	scrubbed := newPlayer()
	for _, d := range []time.Duration{1400 * time.Millisecond, 600 * time.Millisecond, 1900 * time.Millisecond, 1001 * time.Millisecond, at} {
		scrubbed.Seek(d)
	}
	if got := scrubbed.ActiveParticleEmitters3D()[0].Particles(); !reflect.DeepEqual(got, want) {
		t.Fatalf("particles after scrubbing differ from a fresh Seek: %d vs %d particles", len(got), len(want))
	}
}

func TestControlParticles3DWorldSpaceWithoutTargetAndLoader(t *testing.T) {
	var loaded []string
	cfg, err := particles.UnmarshalConfig3DYAML([]byte(sparks3DYAML))
	if err != nil {
		t.Fatal(err)
	}
	cfg.Seed = 0
	tl, err := cutscene.NewTimelinePlayer(sparksCutscene(t, "offset: [1, 2, 3], particles3d: fx/sparks.particles3d.yaml"), cutscene.TimelineTarget{
		Scene3D: &cutscene.Scene3DTarget{Built: anvilScene(t)},
		LoadParticles3D: func(path string) (particles.Emitter3DConfig, error) {
			loaded = append(loaded, path)
			return cfg, nil
		},
	})
	if err != nil {
		t.Fatalf("NewTimelinePlayer: %v", err)
	}
	if !slices.Equal(loaded, []string{"fx/sparks.particles3d.yaml"}) {
		t.Fatalf("LoadParticles3D calls = %v", loaded)
	}
	tl.Seek(time.Second)
	ems := tl.ActiveParticleEmitters3D()
	if len(ems) != 1 || ems[0].Position != (math3d.Vec3{X: 1, Y: 2, Z: 3}) {
		t.Fatalf("emitters = %v, want one at (1, 2, 3)", ems)
	}
	if ems[0].Seed != 1 {
		t.Fatalf("seed = %d, want 0 replaced by 1", ems[0].Seed)
	}
}

func TestControlParticles3DNestedCutscene(t *testing.T) {
	fsys := particles3DFS()
	fsys["cutscenes/fx.cutscene.yaml"] = &fstest.MapFile{Data: []byte("version: 2\nkind: timeline\nlength: 1s\ntracks:\n  - kind: control\n    clips:\n      - {start: 0s, duration: 1s, particles3d: fx/sparks.particles3d.yaml}\n")}
	c := mustParseCutscene(t, "version: 2\nkind: timeline\nlength: 2s\ntracks:\n  - kind: control\n    clips:\n      - {start: 0.5s, duration: 1s, cutscene: cutscenes/fx.cutscene.yaml}\n")
	tl, err := cutscene.NewTimelinePlayer(c, cutscene.TimelineTarget{Scene3D: &cutscene.Scene3DTarget{Built: anvilScene(t)}, FS: fsys})
	if err != nil {
		t.Fatalf("NewTimelinePlayer: %v", err)
	}
	tl.Seek(time.Second)
	if n := len(tl.ActiveParticleEmitters3D()); n != 1 {
		t.Fatalf("active nested emitters = %d, want 1", n)
	}
	tl.Seek(1800 * time.Millisecond)
	if n := len(tl.ActiveParticleEmitters3D()); n != 0 {
		t.Fatalf("active nested emitters after the clip = %d, want 0", n)
	}
}

func TestControlParticles3DRefusals(t *testing.T) {
	badFS := fstest.MapFS{"fx/sparks.particles3d.yaml": {Data: []byte("version: 1\nbogus: 1\n")}}
	for _, tc := range []struct {
		name   string
		target cutscene.TimelineTarget
		clip   string
		field  string
	}{
		{name: "2D scene", target: cutscene.TimelineTarget{Scene: floor1Scene(t), FS: particles3DFS()}, clip: "particles3d: fx/sparks.particles3d.yaml", field: "tracks[0].clips[0].particles3d"},
		{name: "old scene version", target: cutscene.TimelineTarget{Doc: &sceneformat.SceneDoc{Version: 2, Layers: []sceneformat.LayerDoc{{Name: "world"}}}, FS: particles3DFS()}, clip: "particles3d: fx/sparks.particles3d.yaml", field: "tracks[0].clips[0].particles3d"},
		{name: "missing target", target: cutscene.TimelineTarget{Scene3D: &cutscene.Scene3DTarget{Built: anvilScene(t)}, FS: particles3DFS()}, clip: "target: nowhere, particles3d: fx/sparks.particles3d.yaml", field: "tracks[0].clips[0].target"},
		{name: "malformed definition", target: cutscene.TimelineTarget{Scene3D: &cutscene.Scene3DTarget{Built: anvilScene(t)}, FS: badFS}, clip: "particles3d: fx/sparks.particles3d.yaml", field: "tracks[0].clips[0].particles3d"},
		{name: "missing definition", target: cutscene.TimelineTarget{Scene3D: &cutscene.Scene3DTarget{Built: anvilScene(t)}, FS: fstest.MapFS{}}, clip: "particles3d: fx/sparks.particles3d.yaml", field: "tracks[0].clips[0].particles3d"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := cutscene.NewTimelinePlayer(sparksCutscene(t, tc.clip), tc.target)
			var fieldErr *cutscene.TimelineFieldError
			if !errors.As(err, &fieldErr) {
				t.Fatalf("NewTimelinePlayer error %v has no TimelineFieldError", err)
			}
			if fieldErr.Field != tc.field {
				t.Fatalf("field = %q, want %q (%v)", fieldErr.Field, tc.field, err)
			}
		})
	}
}
