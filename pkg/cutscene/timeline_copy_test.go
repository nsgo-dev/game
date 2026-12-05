package cutscene_test

import (
	"errors"
	"image"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/cutscene"
	"github.com/nsgo-dev/game/pkg/gametest"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
)

// copySceneDoc is the scene of #3247's repro: a cart and a lamp above and beside it.
func copySceneDoc() *sceneformat.SceneDoc {
	return &sceneformat.SceneDoc{Version: sceneformat.CurrentVersion, Layers: []sceneformat.LayerDoc{{Name: "world", Objects: []sceneformat.ObjectDoc{
		{ID: "cart", Mesh: "box", Y: 0.5},
		{ID: "lamp", Mesh: "sphere", X: 3, Y: 2, ScaleX: f32(0.4), ScaleY: f32(0.4), ScaleZ: f32(0.4)},
	}}}}
}

const copyReproTracks = `  - id: cart
    kind: actor
    target: cart
    clips:
      - {id: drive, start: 0s, duration: 4s, action: move3d, fromPos: [-4, 0.5, 0], toPos: [4, 0.5, 0], toRot: [0, 180, 0]}
  - id: lamp_rides_cart
    kind: copy
    target: lamp
    clips:
      - {id: ride, start: 1s, duration: 3s, target: cart, location: xyz, rotation: "y", offset: [0, 1.5, 0], easeIn: 500ms}
`

func parseCopyCutscene(t *testing.T, length, tracks string) cutscene.Cutscene {
	t.Helper()
	c, err := cutscene.Parse([]byte("version: 2\nkind: timeline\nlength: " + length + "\ntracks:\n" + tracks))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func buildCopyPlayer(t *testing.T, doc *sceneformat.SceneDoc, c cutscene.Cutscene) (*cutscene.TimelinePlayer, *scenemodel.Built) {
	t.Helper()
	built, err := scenemodel.Build(doc, scene3d.NewNode("root"), nil)
	if err != nil {
		t.Fatal(err)
	}
	p, err := cutscene.NewTimelinePlayer(c, cutscene.TimelineTarget{Scene3D: &cutscene.Scene3DTarget{Built: built, Doc: doc}})
	if err != nil {
		t.Fatal(err)
	}
	return p, built
}

func worldOf(built *scenemodel.Built, id string) (math3d.Vec3, math3d.Quat, math3d.Vec3) {
	pos, rot, scale, ok := built.Objects[id].WorldMatrix().Decompose()
	if !ok {
		panic("world matrix of " + id + " does not decompose")
	}
	return pos, rot, scale
}

// docWorldOf builds doc afresh and returns id's world position, so a test sees what a renderer that rebuilds from the scene document draws.
func docWorldOf(t *testing.T, doc *sceneformat.SceneDoc, id string) math3d.Vec3 {
	t.Helper()
	built, err := scenemodel.Build(doc, scene3d.NewNode("root"), nil)
	if err != nil {
		t.Fatal(err)
	}
	pos, _, _ := worldOf(built, id)
	return pos
}

func nearVec(a, b math3d.Vec3) bool { return a.Sub(b).Len() < 1e-4 }

func yawOf(q math3d.Quat) float64 {
	f := q.RotateVec3(math3d.Vec3Forward())
	return math.Atan2(float64(-f.X), float64(-f.Z))
}

func angleNear(a, b float64) bool { return math.Abs(math.Remainder(a-b, 2*math.Pi)) < 1e-3 }

func TestTimelineCopyLampRidesCart(t *testing.T) {
	doc := copySceneDoc()
	p, built := buildCopyPlayer(t, doc, parseCopyCutscene(t, "4s", copyReproTracks))
	initPos, _, initScale := worldOf(built, "lamp")

	for _, at := range []time.Duration{1500 * time.Millisecond, 2 * time.Second, 2700 * time.Millisecond, 3500 * time.Millisecond, 4 * time.Second} {
		p.Seek(at)
		cartPos, cartRot, _ := worldOf(built, "cart")
		lampPos, lampRot, lampScale := worldOf(built, "lamp")
		if want := cartPos.Add(math3d.Vec3{Y: 1.5}); !nearVec(lampPos, want) {
			t.Fatalf("at %v lamp at %v, want %v", at, lampPos, want)
		}
		if !angleNear(yawOf(lampRot), yawOf(cartRot)) {
			t.Fatalf("at %v lamp yaw %v, want the cart's %v", at, yawOf(lampRot), yawOf(cartRot))
		}
		// The lamp starts unrotated, so copying only the cart's yaw must leave it turned about +Y alone: no pitch or roll.
		if up := lampRot.RotateVec3(math3d.Vec3Up()); !nearVec(up, math3d.Vec3Up()) {
			t.Fatalf("at %v lamp up axis %v, want +Y (pitch and roll kept)", at, up)
		}
		if !nearVec(lampScale, initScale) {
			t.Fatalf("at %v lamp scale %v, want %v", at, lampScale, initScale)
		}
		if got := docWorldOf(t, doc, "lamp"); !nearVec(got, lampPos) {
			t.Fatalf("at %v scene document puts the lamp at %v, node at %v", at, got, lampPos)
		}
	}

	// Before the clip the lamp keeps its scene-file transform; half way through easeIn it sits between that and the copied pose.
	p.Seek(500 * time.Millisecond)
	if got, _, _ := worldOf(built, "lamp"); !nearVec(got, initPos) {
		t.Fatalf("before the clip lamp at %v, want %v", got, initPos)
	}
	p.Seek(1250 * time.Millisecond)
	cartPos, _, _ := worldOf(built, "cart")
	full := cartPos.Add(math3d.Vec3{Y: 1.5})
	got, _, _ := worldOf(built, "lamp")
	if d0, d1 := got.Sub(initPos).Len(), got.Sub(full).Len(); d0 < 1e-3 || d1 < 1e-3 {
		t.Fatalf("during easeIn lamp at %v, want between %v and %v", got, initPos, full)
	}

	p.Reset()
	if got, _, _ := worldOf(built, "lamp"); !nearVec(got, initPos) {
		t.Fatalf("after Reset lamp at %v, want %v", got, initPos)
	}
	if o := doc.Layers[0].Objects[1]; o.X != 3 || o.Y != 2 || o.PosZ != 0 || o.RotY != 0 {
		t.Fatalf("after Reset lamp document = %+v", o)
	}
}

func TestTimelineCopySeekMatchesStepping(t *testing.T) {
	// A partial-influence clip before the repro's ride: evaluating it over the previous frame's result instead of the restored pose would drift towards the cart.
	tracks := strings.Replace(copyReproTracks, "      - {id: ride,", "      - {id: lean, start: 0s, duration: 1s, target: cart, location: x, influence: 0.5}\n      - {id: ride,", 1)
	c := parseCopyCutscene(t, "4s", tracks)
	stepped, steppedBuilt := buildCopyPlayer(t, copySceneDoc(), c)
	stepped.Play()
	want := map[time.Duration]math3d.Mat4{}
	for at := time.Duration(0); at <= 4*time.Second; at += 250 * time.Millisecond {
		if at > 0 {
			stepped.Update(250 * time.Millisecond)
		}
		want[at] = steppedBuilt.Objects["lamp"].WorldMatrix()
	}
	seeker, seekerBuilt := buildCopyPlayer(t, copySceneDoc(), c)
	for _, at := range []time.Duration{3 * time.Second, 500 * time.Millisecond, 4 * time.Second, 1250 * time.Millisecond, 0, 2750 * time.Millisecond, 750 * time.Millisecond, 3 * time.Second} {
		seeker.Seek(at)
		if got := seekerBuilt.Objects["lamp"].WorldMatrix(); !got.ApproxEqual(want[at], 1e-4) {
			t.Fatalf("Seek(%v) lamp world %v, stepping gives %v", at, got, want[at])
		}
	}
}

func TestTimelineCopyAxisMasksAndMix(t *testing.T) {
	doc := func() *sceneformat.SceneDoc {
		return &sceneformat.SceneDoc{Version: sceneformat.CurrentVersion, Layers: []sceneformat.LayerDoc{{Name: "world", Objects: []sceneformat.ObjectDoc{
			{ID: "src", Mesh: "box", X: 1, Y: 2, PosZ: 3, RotX: 0.3, RotY: 0.5, RotZ: 0.2, ScaleX: f32(2), ScaleY: f32(3), ScaleZ: f32(4)},
			{ID: "obj", Mesh: "box", X: -1, Y: -2, PosZ: -3, RotX: -0.1, RotY: 0.4, RotZ: 0.1, ScaleX: f32(0.5), ScaleY: f32(0.5), ScaleZ: f32(0.5)},
		}}}}
	}
	run := func(t *testing.T, clip string) (*scenemodel.Built, math3d.Mat4) {
		t.Helper()
		d := doc()
		p, built := buildCopyPlayer(t, d, parseCopyCutscene(t, "1s", "  - kind: copy\n    target: obj\n    clips:\n      - "+clip+"\n"))
		before := built.Objects["obj"].WorldMatrix()
		p.Seek(500 * time.Millisecond)
		return built, before
	}

	t.Run("location y with offset", func(t *testing.T) {
		built, before := run(t, "{start: 0s, duration: 1s, target: src, location: \"y\", offset: [5, 1, 5]}")
		pos, rot, scale := worldOf(built, "obj")
		bPos, bRot, bScale, _ := before.Decompose()
		if want := (math3d.Vec3{X: bPos.X, Y: 3, Z: bPos.Z}); !nearVec(pos, want) {
			t.Fatalf("pos = %v, want %v", pos, want)
		}
		if !rot.ApproxEqual(bRot, 1e-5) || !nearVec(scale, bScale) {
			t.Fatalf("rotation or scale changed: %v %v", rot, scale)
		}
	})
	t.Run("rotation x", func(t *testing.T) {
		built, before := run(t, "{start: 0s, duration: 1s, target: src, rotation: x}")
		_, rot, _ := worldOf(built, "obj")
		_, bRot, _, _ := before.Decompose()
		_, sRot, _ := worldOf(built, "src")
		gx, gy, gz := sceneRot(rot)
		_, by, bz := sceneRot(bRot)
		sx, _, _ := sceneRot(sRot)
		if !angleNear(gx, sx) || !angleNear(gy, by) || !angleNear(gz, bz) {
			t.Fatalf("rot = %v %v %v, want %v %v %v", gx, gy, gz, sx, by, bz)
		}
	})
	t.Run("scale xyz", func(t *testing.T) {
		built, before := run(t, "{start: 0s, duration: 1s, target: src, scale: xyz}")
		pos, rot, scale := worldOf(built, "obj")
		bPos, bRot, _, _ := before.Decompose()
		if !nearVec(scale, math3d.Vec3{X: 2, Y: 3, Z: 4}) || !nearVec(pos, bPos) || !rot.ApproxEqual(bRot, 1e-5) {
			t.Fatalf("pos/rot/scale = %v %v %v", pos, rot, scale)
		}
	})
	t.Run("rotation xyz", func(t *testing.T) {
		built, _ := run(t, "{start: 0s, duration: 1s, target: src, rotation: zyx}")
		_, rot, _ := worldOf(built, "obj")
		_, sRot, _ := worldOf(built, "src")
		if !rot.ApproxEqual(sRot, 1e-4) && !rot.ApproxEqual(math3d.Quat{X: -sRot.X, Y: -sRot.Y, Z: -sRot.Z, W: -sRot.W}, 1e-4) {
			t.Fatalf("rot = %v, want %v", rot, sRot)
		}
	})
	t.Run("mix add", func(t *testing.T) {
		built, before := run(t, "{start: 0s, duration: 1s, target: src, location: xz, scale: x, mix: add}")
		pos, _, scale := worldOf(built, "obj")
		bPos, _, bScale, _ := before.Decompose()
		if want := (math3d.Vec3{X: bPos.X + 1, Y: bPos.Y, Z: bPos.Z + 3}); !nearVec(pos, want) {
			t.Fatalf("pos = %v, want %v", pos, want)
		}
		if want := (math3d.Vec3{X: bScale.X * 2, Y: bScale.Y, Z: bScale.Z}); !nearVec(scale, want) {
			t.Fatalf("scale = %v, want %v", scale, want)
		}
	})
	t.Run("influence", func(t *testing.T) {
		built, before := run(t, "{start: 0s, duration: 1s, target: src, location: xyz, influence: 0.25}")
		pos, _, _ := worldOf(built, "obj")
		bPos, _, _, _ := before.Decompose()
		if want := bPos.Lerp(math3d.Vec3{X: 1, Y: 2, Z: 3}, 0.25); !nearVec(pos, want) {
			t.Fatalf("pos = %v, want %v", pos, want)
		}
	})
}

// sceneRot decomposes q into the scene's rotX, rotY and rotZ (q = Rz * Ry * Rx).
func sceneRot(q math3d.Quat) (x, y, z float64) {
	nx, ny, nz := q.Norm().Conj().ToEulerXYZ()
	return -float64(nx), -float64(ny), -float64(nz)
}

func TestTimelineCopyParentedObjectAndSource(t *testing.T) {
	doc := &sceneformat.SceneDoc{Version: sceneformat.CurrentVersion, Layers: []sceneformat.LayerDoc{{Name: "world", Objects: []sceneformat.ObjectDoc{
		{ID: "rig", Mesh: "box", X: 2, Y: 1, PosZ: -1, RotY: 0.7, RotX: 0.2, ScaleX: f32(2), ScaleY: f32(2), ScaleZ: f32(2), Children: []sceneformat.ObjectDoc{
			{ID: "lamp", Mesh: "sphere", X: 1, Y: 0.5, RotZ: 0.3},
		}},
		{ID: "car", Mesh: "box", X: -3, PosZ: 4, RotY: -1.1, Children: []sceneformat.ObjectDoc{
			{ID: "seat", Mesh: "box", X: 0.5, Y: 1, PosZ: 0.25, RotX: 0.4},
		}},
	}}}}
	p, built := buildCopyPlayer(t, doc, parseCopyCutscene(t, "1s", "  - kind: copy\n    target: lamp\n    clips:\n      - {start: 0s, duration: 1s, target: seat, location: xyz, rotation: xyz}\n"))
	p.Seek(500 * time.Millisecond)
	seatPos, seatRot, _ := worldOf(built, "seat")
	lampPos, lampRot, _ := worldOf(built, "lamp")
	if !nearVec(lampPos, seatPos) {
		t.Fatalf("lamp at %v, want the seat's %v", lampPos, seatPos)
	}
	if lampRot.Dot(seatRot) < 0 {
		lampRot = math3d.Quat{X: -lampRot.X, Y: -lampRot.Y, Z: -lampRot.Z, W: -lampRot.W}
	}
	if !lampRot.ApproxEqual(seatRot, 1e-4) {
		t.Fatalf("lamp rotation %v, want the seat's %v", lampRot, seatRot)
	}
	if got := docWorldOf(t, doc, "lamp"); !nearVec(got, seatPos) {
		t.Fatalf("scene document puts the lamp at %v, want %v", got, seatPos)
	}
}

func TestTimelineCopyChainsInFileOrderAndFeedsCamera(t *testing.T) {
	doc := &sceneformat.SceneDoc{Version: sceneformat.CurrentVersion, Layers: []sceneformat.LayerDoc{{Name: "world", Objects: []sceneformat.ObjectDoc{
		{ID: "a", Mesh: "box", X: 5, Y: 1, PosZ: -2},
		{ID: "b", Mesh: "box"},
		{ID: "c", Mesh: "box", X: -7},
	}}}}
	c := parseCopyCutscene(t, "1s", `  - kind: copy
    target: b
    clips:
      - {start: 0s, duration: 1s, target: a, location: xyz}
  - kind: copy
    target: c
    clips:
      - {start: 0s, duration: 1s, target: b, location: xyz, offset: [0, 2, 0]}
  - kind: camera
    clips:
      - {start: 0s, duration: 1s, action: shot, pos: [0, 10, 10], target: c}
`)
	p, built := buildCopyPlayer(t, doc, c)
	p.Seek(500 * time.Millisecond)
	cPos, _, _ := worldOf(built, "c")
	if want := (math3d.Vec3{X: 5, Y: 3, Z: -2}); !nearVec(cPos, want) {
		t.Fatalf("c at %v, want %v (b copied from a first)", cPos, want)
	}
	cam, ok := p.Camera3D()
	if !ok {
		t.Fatal("no 3D camera")
	}
	fwd := cam.Rot.RotateVec3(math3d.Vec3Forward()).Norm()
	if want := cPos.Sub(math3d.Vec3{Y: 10, Z: 10}).Norm(); !nearVec(fwd, want) {
		t.Fatalf("camera looks along %v, want towards c along %v", fwd, want)
	}
}

func TestTimelineCopyDocTarget(t *testing.T) {
	doc := copySceneDoc()
	c := parseCopyCutscene(t, "4s", copyReproTracks)
	p, err := cutscene.NewTimelinePlayer(c, cutscene.TimelineTarget{Doc: doc})
	if err != nil {
		t.Fatal(err)
	}
	p.Seek(3 * time.Second)
	cart := docWorldOf(t, doc, "cart")
	if got, want := docWorldOf(t, doc, "lamp"), cart.Add(math3d.Vec3{Y: 1.5}); !nearVec(got, want) {
		t.Fatalf("lamp at %v, want %v", got, want)
	}
	p.Seek(0)
	if got := docWorldOf(t, doc, "lamp"); !nearVec(got, math3d.Vec3{X: 3, Y: 2}) {
		t.Fatalf("before the clip lamp at %v, want its scene-file position", got)
	}
}

func TestTimelineCopyRefusesSceneMismatches(t *testing.T) {
	parented := func() *sceneformat.SceneDoc {
		d := copySceneDoc()
		d.Layers[0].Objects[1].Children = []sceneformat.ObjectDoc{{ID: "bulb", Mesh: "sphere"}}
		return d
	}
	for _, tc := range []struct {
		name, tracks, field, want string
		doc                       *sceneformat.SceneDoc
	}{
		{"missing object", "  - kind: copy\n    target: ghost\n    clips:\n      - {start: 0s, duration: 1s, target: cart, location: x}\n", "tracks[0].target", `no object "ghost"`, copySceneDoc()},
		{"missing source", "  - kind: copy\n    target: lamp\n    clips:\n      - {start: 0s, duration: 1s, target: ghost, location: x}\n", "tracks[0].clips[0].target", `no copy source "ghost"`, copySceneDoc()},
		{"descendant source", "  - kind: copy\n    target: lamp\n    clips:\n      - {start: 0s, duration: 1s, target: bulb, location: x}\n", "tracks[0].clips[0].target", "below it", parented()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := cutscene.NewTimelinePlayer(parseCopyCutscene(t, "1s", tc.tracks), cutscene.TimelineTarget{Doc: tc.doc})
			var fe *cutscene.TimelineFieldError
			if !errors.As(err, &fe) || fe.Field != tc.field || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %s refusal containing %q", err, tc.field, tc.want)
			}
		})
	}

	scene2D := &sceneformat.SceneDoc{Version: sceneformat.CurrentVersion, Layers: []sceneformat.LayerDoc{{Name: "world", Objects: []sceneformat.ObjectDoc{{ID: "cart"}, {ID: "lamp"}}}}}
	_, err := cutscene.NewTimelinePlayer(parseCopyCutscene(t, "1s", "  - kind: copy\n    target: lamp\n    clips:\n      - {start: 0s, duration: 1s, target: cart, location: x}\n"), cutscene.TimelineTarget{Doc: scene2D})
	var fe *cutscene.TimelineFieldError
	if !errors.As(err, &fe) || fe.Field != "tracks[0].kind" {
		t.Fatalf("2D scene error = %v, want a tracks[0].kind refusal", err)
	}
}

// TestTimelineCopyGolden renders #3247's repro (a lamp riding a cart, with a floor added for depth) at 2.5s through scenemodel.Renderer on the software GPU and compares it against testdata/golden/copy3d.png. UPDATE_GOLDEN=1 rewrites the reference.
func TestTimelineCopyGolden(t *testing.T) {
	const (
		width  = 160
		height = 100
	)
	doc := copySceneDoc()
	doc.Layers[0].Objects = append([]sceneformat.ObjectDoc{{ID: "floor", Mesh: "box", Y: -0.2, ScaleX: f32(12), ScaleY: f32(0.4), ScaleZ: f32(12)}}, doc.Layers[0].Objects...)
	built, err := scenemodel.Build(doc, scene3d.NewNode("root"), nil)
	if err != nil {
		t.Fatal(err)
	}
	sr := gpu.NewSoftwareRenderer(width, height, gpu.FormatDepth24Plus)
	t.Cleanup(sr.Close)
	r, err := scenemodel.NewRenderer(nil, sr.Device(), built, scenemodel.RendererOptions{DepthFormat: gpu.FormatDepth24Plus})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })

	c := parseCopyCutscene(t, "4s", `  - id: camera
    kind: camera
    clips:
      - {id: wide, start: 0s, duration: 4s, action: shot, pos: [0, 6, 12], lookAt: [0, 0, 0], fov: 50}
`+copyReproTracks)
	tl, err := cutscene.NewTimelinePlayer(c, cutscene.TimelineTarget{Scene3D: &cutscene.Scene3DTarget{Built: built, Doc: doc, Renderer: r, Aspect: float32(width) / float32(height)}})
	if err != nil {
		t.Fatal(err)
	}
	tl.Seek(2500 * time.Millisecond)
	cartPos, _, _ := worldOf(built, "cart")
	if lampPos, _, _ := worldOf(built, "lamp"); !nearVec(lampPos, cartPos.Add(math3d.Vec3{Y: 1.5})) {
		t.Fatalf("lamp at %v, want 1.5 above the cart at %v", lampPos, cartPos)
	}

	cam, ok := tl.Camera3D()
	if !ok {
		t.Fatal("Camera3D returned false")
	}
	lights := render3d.LightRig{
		Ambient: render3d.AmbientLight{Color: math3d.Vec3{X: 0.45, Y: 0.55, Z: 0.72}, Intensity: 0.35},
		Directional: []render3d.DirectionalLight{{
			Direction: math3d.Vec3{X: -0.5, Y: -0.9, Z: -0.6}.Norm(),
			Color:     math3d.Vec3{X: 1, Y: 0.96, Z: 0.9},
			Intensity: 2.0,
		}},
	}
	if _, err := r.Prepare(&cam, lights); err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	enc := sr.Device().BeginEncoder()
	pass := enc.BeginRenderPass(gpu.RenderPassDesc{
		Label:            "cutscene3d.copy.golden",
		ColorAttachments: []gpu.ColorAttachment{{LoadOp: gpu.LoadClear, StoreOp: gpu.StoreStore, ClearColor: core.RGB(0x1e293b)}},
		DepthStencil:     &gpu.DepthStencilAttachment{DepthLoadOp: gpu.LoadClear, DepthStoreOp: gpu.StoreDiscard, ClearDepth: 1},
	})
	r.Draw(pass)
	pass.End()
	sr.Device().Submit(enc.Finish())
	sr.WaitIdle()
	if err := sr.LastError(); err != nil {
		t.Fatalf("software renderer: %v", err)
	}
	src := sr.Image()
	img := image.NewRGBA(src.Bounds())
	copy(img.Pix, src.Pix)
	assertGolden3D(t, gametest.GoldenPath("", "copy3d"), img)
}
