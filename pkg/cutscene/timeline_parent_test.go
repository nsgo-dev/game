package cutscene_test

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/cutscene"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// pickupSceneDoc is the repro of #3246: a cup on a table, a hand above it, a tray to put the cup on, and a lid on the cup's own track. The cup sits under a scaled shelf so its local space differs from world space.
func pickupSceneDoc() *sceneformat.SceneDoc {
	return &sceneformat.SceneDoc{Version: sceneformat.CurrentVersion, Layers: []sceneformat.LayerDoc{{Name: "world", Objects: []sceneformat.ObjectDoc{
		{ID: "table", Y: 0.5, ScaleX: f32(2), ScaleZ: f32(1), Mesh: "box"},
		{ID: "shelf", X: 0.25, ScaleX: f32(2), ScaleY: f32(2), ScaleZ: f32(2), Children: []sceneformat.ObjectDoc{
			{ID: "cup", X: 0.125, Y: 0.575, ScaleX: f32(0.1), ScaleY: f32(0.15), ScaleZ: f32(0.1), Mesh: "cylinder"},
		}},
		{ID: "hand", Y: 1.45, ScaleX: f32(0.25), ScaleY: f32(0.25), ScaleZ: f32(0.25), Mesh: "sphere"},
		{ID: "tray", X: 2, Y: 0.8, RotY: math.Pi / 2, Mesh: "box"},
		{ID: "lid", X: 0.5, Y: 1.4, Mesh: "box"},
	}}}}
}

const pickupCutscene = `version: 2
kind: timeline
length: 3s
tracks:
  - kind: actor
    target: hand
    clips:
      - {start: 1s, duration: 1s, action: move3d, toPos: [-1.5, 2, 0.5], toYaw: 0}
  - kind: parent
    target: cup
    clips:
      - {start: 1s, duration: 1s, parent: hand, hold: true}
`

func buildPickup(t *testing.T) (*sceneformat.SceneDoc, *scenemodel.Built) {
	t.Helper()
	doc := pickupSceneDoc()
	built, err := scenemodel.Build(doc, scene3d.NewNode("root"), nil)
	if err != nil {
		t.Fatalf("scenemodel.Build: %v", err)
	}
	return doc, built
}

func newParentPlayer(t *testing.T, src string, built *scenemodel.Built) *cutscene.TimelinePlayer {
	t.Helper()
	c, err := cutscene.Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	p, err := cutscene.NewTimelinePlayer(c, cutscene.TimelineTarget{Scene3D: &cutscene.Scene3DTarget{Built: built}})
	if err != nil {
		t.Fatalf("NewTimelinePlayer: %v", err)
	}
	return p
}

func assertMat4Near(t *testing.T, label string, got, want math3d.Mat4, tol float32) {
	t.Helper()
	for i := range got {
		if math.Abs(float64(got[i]-want[i])) > float64(tol) {
			t.Fatalf("%s = %v, want %v (tol %v)", label, got, want, tol)
		}
	}
}

func TestTimelineParentCarriesAndDropsTheCup(t *testing.T) {
	_, built := buildPickup(t)
	tl := newParentPlayer(t, pickupCutscene, built)
	cup, hand := built.Objects["cup"], built.Objects["hand"]
	rest := cup.WorldMatrix()
	cupAt := math3d.Vec3{X: 0.5, Y: 1.15}

	tl.Seek(500 * time.Millisecond)
	assertMat4Near(t, "cup before the clip", cup.WorldMatrix(), rest, 1e-5)
	tl.Seek(time.Second)
	assertMat4Near(t, "cup at the clip start", cup.WorldMatrix(), rest, 1e-5)
	handStart := drawnPos(hand)

	for _, at := range []time.Duration{1250 * time.Millisecond, 1500 * time.Millisecond, 1999 * time.Millisecond} {
		tl.Seek(at)
		moved := drawnPos(hand).Sub(handStart)
		assertVec3Near(t, "cup while carried", drawnPos(cup), cupAt.Add(moved), 1e-4)
		assertMat4Near(t, "cup world while carried", cup.WorldMatrix(), math3d.Translate(moved).Mul(rest), 1e-4)
	}

	release := cupAt.Add(math3d.Vec3{X: -1.5, Y: 2, Z: 0.5}.Sub(handStart))
	for _, at := range []time.Duration{2 * time.Second, 2500 * time.Millisecond, 3 * time.Second} {
		tl.Seek(at)
		assertVec3Near(t, "cup after release", drawnPos(cup), release, 1e-4)
	}
	// The cup is written in the space of its authored parent, the shelf, which the player does not move.
	if cup.Parent() != built.Objects["shelf"] {
		t.Fatal("the player changed the scene graph")
	}
	cupDoc := cup.UserData.(*sceneformat.ObjectDoc)
	if got := (math3d.Vec3{X: cupDoc.X, Y: cupDoc.Y, Z: cupDoc.PosZ}); math.Abs(float64(got.Sub(cup.Local.Pos).Len())) > 1e-5 {
		t.Fatalf("cup document position = %v, node local position = %v", got, cup.Local.Pos)
	}

	tl.Reset()
	assertMat4Near(t, "cup after Reset", cup.WorldMatrix(), rest, 1e-6)
	if cupDoc.X != 0.125 || cupDoc.Y != 0.575 || cupDoc.PosZ != 0 {
		t.Fatalf("cup document after Reset = %v, %v, %v", cupDoc.X, cupDoc.Y, cupDoc.PosZ)
	}
}

func TestTimelineParentSeekMatchesSteppedUpdate(t *testing.T) {
	_, stepBuilt := buildPickup(t)
	stepped := newParentPlayer(t, pickupCutscene, stepBuilt)
	_, seekBuilt := buildPickup(t)
	seeker := newParentPlayer(t, pickupCutscene, seekBuilt)
	stepped.Play()
	var now time.Duration
	for _, at := range []time.Duration{500 * time.Millisecond, 1500 * time.Millisecond, 2500 * time.Millisecond} {
		for now < at {
			stepped.Update(50 * time.Millisecond)
			now += 50 * time.Millisecond
		}
		seeker.Seek(at)
		assertMat4Near(t, "cup seeked against stepped at "+at.String(), seekBuilt.Objects["cup"].WorldMatrix(), stepBuilt.Objects["cup"].WorldMatrix(), 1e-5)
	}
	// Backwards across the release and into the clip.
	want := seekBuilt.Objects["cup"].WorldMatrix()
	seeker.Seek(1200 * time.Millisecond)
	seeker.Seek(2500 * time.Millisecond)
	assertMat4Near(t, "cup after seeking back and forth", seekBuilt.Objects["cup"].WorldMatrix(), want, 1e-5)
}

func TestTimelineParentReleasesWithoutHold(t *testing.T) {
	_, built := buildPickup(t)
	tl := newParentPlayer(t, strings.Replace(pickupCutscene, ", hold: true", "", 1), built)
	cup := built.Objects["cup"]
	rest := cup.Local
	tl.Seek(1500 * time.Millisecond)
	if cup.Local == rest {
		t.Fatal("cup did not follow the hand")
	}
	tl.Seek(2500 * time.Millisecond)
	if cup.Local != rest {
		t.Fatalf("cup after a clip without hold = %v, want its authored pose %v", cup.Local, rest)
	}
}

func TestTimelineParentFollowsARotatingNonUniformlyScaledParent(t *testing.T) {
	_, built := buildPickup(t)
	built.Objects["hand"].Local.Scale = math3d.Vec3{X: 0.5, Y: 0.25, Z: 0.25}
	const src = `version: 2
kind: timeline
length: 2s
tracks:
  - kind: actor
    target: hand
    clips:
      - {start: 0s, duration: 2s, action: move3d, toPos: [1, 2, 0], fromRot: [0, 0, 0], toRot: [30, 90, 0]}
  - kind: parent
    target: cup
    clips:
      - {start: 0s, duration: 2s, parent: hand}
`
	tl := newParentPlayer(t, src, built)
	cup, hand := built.Objects["cup"], built.Objects["hand"]
	tl.Seek(0)
	handInv, ok := hand.WorldMatrix().Inverse()
	if !ok {
		t.Fatal("hand world matrix is singular")
	}
	offset := handInv.Mul(cup.WorldMatrix())
	for _, at := range []time.Duration{500 * time.Millisecond, time.Second, 2 * time.Second} {
		tl.Seek(at)
		assertMat4Near(t, "cup world at "+at.String(), cup.WorldMatrix(), hand.WorldMatrix().Mul(offset), 1e-4)
	}
}

func TestTimelineParentPlacesAtPosAndEulerWithoutKeepWorld(t *testing.T) {
	_, built := buildPickup(t)
	const src = `version: 2
kind: timeline
length: 2s
tracks:
  - kind: parent
    target: cup
    clips:
      - {start: 0s, duration: 1s, parent: tray, keepWorld: false, pos: [0, 0.6, 0.2], euler: [0, 45, 0]}
`
	tl := newParentPlayer(t, src, built)
	cup, tray := built.Objects["cup"], built.Objects["tray"]
	tl.Seek(500 * time.Millisecond)
	cupScale := cup.WorldTransform().Scale
	want := tray.WorldMatrix().Mul(math3d.TRS(math3d.Vec3{Y: 0.6, Z: 0.2}, math3d.QuatFromAxisAngle(math3d.Vec3Up(), math3d.DegToRad(45)), math3d.Vec3{X: 1, Y: 1, Z: 1}))
	assertMat4Near(t, "cup placed on the tray", cup.WorldMatrix(), want, 1e-4)
	assertVec3Near(t, "cup scale", cupScale, math3d.Vec3{X: 1, Y: 1, Z: 1}, 1e-4)
}

func TestTimelineParentTwoClipsAndAChain(t *testing.T) {
	_, built := buildPickup(t)
	const src = `version: 2
kind: timeline
length: 4s
tracks:
  - kind: actor
    target: hand
    clips:
      - {start: 0s, duration: 1s, action: move3d, toPos: [0, 2, 0], toYaw: 0}
      - {start: 2s, duration: 2s, action: move3d, toPos: [1, 2, 0], toYaw: 0}
  - kind: parent
    target: cup
    clips:
      - {start: 0s, duration: 1s, parent: hand, hold: true}
      - {start: 2s, duration: 2s, parent: hand}
  - kind: parent
    target: lid
    clips:
      - {start: 0s, duration: 4s, parent: cup}
`
	tl := newParentPlayer(t, src, built)
	cup, lid := built.Objects["cup"], built.Objects["lid"]
	lidFromCup := drawnPos(lid).Sub(drawnPos(cup))
	// Raised 0.55 with the hand, held there, then carried 1 along x by the second clip.
	raised := math3d.Vec3{X: 0.5, Y: 1.7}
	for _, tc := range []struct {
		at   time.Duration
		want math3d.Vec3
	}{
		{1500 * time.Millisecond, raised},
		{2 * time.Second, raised},
		{3 * time.Second, raised.Add(math3d.Vec3{X: 0.5})},
		{4 * time.Second, raised.Add(math3d.Vec3{X: 1})},
	} {
		tl.Seek(tc.at)
		assertVec3Near(t, "cup at "+tc.at.String(), drawnPos(cup), tc.want, 1e-4)
		assertVec3Near(t, "lid at "+tc.at.String(), drawnPos(lid), tc.want.Add(lidFromCup), 1e-4)
	}
}

func TestTimelineParentOnSceneDocumentWithoutNodes(t *testing.T) {
	c, err := cutscene.Parse([]byte(pickupCutscene))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	doc := pickupSceneDoc()
	tl, err := cutscene.NewTimelinePlayer(c, cutscene.TimelineTarget{Doc: doc})
	if err != nil {
		t.Fatalf("NewTimelinePlayer: %v", err)
	}
	tl.Seek(2500 * time.Millisecond)
	built, err := scenemodel.Build(doc, scene3d.NewNode("root"), nil)
	if err != nil {
		t.Fatalf("scenemodel.Build: %v", err)
	}
	assertVec3Near(t, "cup from the posed document", drawnPos(built.Objects["cup"]), math3d.Vec3{X: -1, Y: 1.7, Z: 0.5}, 1e-4)
	tl.Reset()
	if cup := doc.Layers[0].Objects[1].Children[0]; cup.X != 0.125 || cup.Y != 0.575 || cup.PosZ != 0 || *cup.ScaleX != 0.1 {
		t.Fatalf("cup after Reset = %+v", cup)
	}
}

func TestNewTimelinePlayerRefusesBadParentTracks(t *testing.T) {
	const head = "version: 2\nkind: timeline\nlength: 1s\ntracks:\n  - kind: parent\n"
	for _, tc := range []struct {
		name, track, field, want string
	}{
		{"missing target", "    target: mug\n    clips:\n      - {start: 0s, duration: 1s, parent: hand}\n", "tracks[0].target", `3D scene has no object "mug"`},
		{"missing parent", "    target: cup\n    clips:\n      - {start: 0s, duration: 1s, parent: hnad}\n", "tracks[0].clips[0].parent", `3D scene has no parent "hnad"`},
		{"parent is the target", "    target: cup\n    clips:\n      - {start: 0s, duration: 1s, parent: cup}\n", "tracks[0].clips[0].parent", `parent "cup" is the object "cup" or below it`},
		{"parent below the target", "    target: shelf\n    clips:\n      - {start: 0s, duration: 1s, parent: cup}\n", "tracks[0].clips[0].parent", `parent "cup" is the object "shelf" or below it`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := cutscene.Parse([]byte(head + tc.track))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			_, built := buildPickup(t)
			_, err = cutscene.NewTimelinePlayer(c, cutscene.TimelineTarget{Scene3D: &cutscene.Scene3DTarget{Built: built}})
			var fe *cutscene.TimelineFieldError
			if err == nil || !strings.Contains(err.Error(), tc.want) || !errors.As(err, &fe) || fe.Field != tc.field {
				t.Fatalf("NewTimelinePlayer error = %v, want %q at %s", err, tc.want, tc.field)
			}
		})
	}
	t.Run("shearing parent", func(t *testing.T) {
		c, err := cutscene.Parse([]byte(head + "    target: cup\n    clips:\n      - {start: 0s, duration: 1s, parent: hand}\n"))
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		_, built := buildPickup(t)
		built.Objects["shelf"].Local.Scale = math3d.Vec3{X: 3, Y: 1, Z: 1}
		built.Objects["hand"].Local.Rot = math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, math3d.DegToRad(30))
		_, err = cutscene.NewTimelinePlayer(c, cutscene.TimelineTarget{Scene3D: &cutscene.Scene3DTarget{Built: built}})
		if err == nil || !strings.Contains(err.Error(), "cannot be expressed") {
			t.Fatalf("NewTimelinePlayer error = %v, want a decomposition refusal", err)
		}
	})
	t.Run("2D scene", func(t *testing.T) {
		c, err := cutscene.Parse([]byte(head + "    target: cup\n"))
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		_, err = cutscene.NewTimelinePlayer(c, cutscene.TimelineTarget{Doc: &sceneformat.SceneDoc{Version: 2, Layers: []sceneformat.LayerDoc{{Name: "world", Objects: []sceneformat.ObjectDoc{{ID: "cup"}}}}}})
		if err == nil || !strings.Contains(err.Error(), "parent tracks") {
			t.Fatalf("NewTimelinePlayer error = %v, want a parent dimension error", err)
		}
	})
}
