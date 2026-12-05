package cutscene_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/cutscene"
	"github.com/nsgo-dev/game/pkg/sceneformat"
)

func TestSimulationTrackRoundTrips(t *testing.T) {
	const source = `version: 2
kind: timeline
length: 3s
tracks:
  - id: sim
    kind: simulation
    clips:
      - id: fall
        start: 500ms
        duration: 2.5s
        hold: true
`
	c, err := cutscene.Parse([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Tracks) != 1 || c.Tracks[0].Kind != cutscene.TrackSimulation || !c.Tracks[0].Clips[0].Hold {
		t.Fatalf("simulation track did not parse: %+v", c.Tracks)
	}
	a, err := cutscene.Encode(c)
	if err != nil {
		t.Fatal(err)
	}
	c2, err := cutscene.Parse(a)
	if err != nil {
		t.Fatal(err)
	}
	b, err := cutscene.Encode(c2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatalf("simulation encoding is not stable:\n%s\n---\n%s", a, b)
	}
}

func TestSimulationTrackOmitsDefaultHold(t *testing.T) {
	const source = "version: 2\nkind: timeline\nlength: 1s\ntracks:\n  - kind: simulation\n    clips:\n      - {start: 0s, duration: 1s}\n"
	c, err := cutscene.Parse([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	if c.Tracks[0].Clips[0].Hold {
		t.Fatal("an omitted hold parsed as true")
	}
	out, err := cutscene.Encode(c)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "hold") {
		t.Fatalf("Encode wrote hold for its default:\n%s", out)
	}
}

func TestSimulationTrackAcceptsSixtySeconds(t *testing.T) {
	const source = "version: 2\nkind: timeline\nlength: 60s\ntracks:\n  - kind: simulation\n    clips:\n      - {start: 0s, duration: 60s}\n"
	if _, err := cutscene.Parse([]byte(source)); err != nil {
		t.Fatalf("Parse refused a 60s simulation clip: %v", err)
	}
}

func TestSimulationTrackRejectsInvalidFields(t *testing.T) {
	for _, tc := range []struct{ name, track, field string }{
		{"target", "  - kind: simulation\n    target: crate", "tracks[0].target"},
		{"too long", "  - kind: simulation\n    clips:\n      - {start: 0s, duration: 60001ms}", "tracks[0].clips[0].duration"},
		{"action", "  - kind: simulation\n    clips:\n      - {start: 0s, duration: 1s, action: move3d}", "tracks[0].clips[0]"},
		{"easing", "  - kind: simulation\n    clips:\n      - {start: 0s, duration: 1s, easing: easeIn}", "tracks[0].clips[0]"},
		{"axis", "  - kind: simulation\n    clips:\n      - {start: 0s, duration: 1s, axis: yaw}", "tracks[0].clips[0]"},
		{"upper", "  - kind: simulation\n    upper: hip", "tracks[0].upper"},
		{"group", "  - kind: simulation\n    group: sfx", "tracks[0].group"},
		{"markers", "  - kind: simulation\n    markers:\n      - {at: 0s, name: go}", "tracks[0].markers"},
		{"overlap", "  - kind: simulation\n    clips:\n      - {start: 0s, duration: 2s}\n      - {start: 1s, duration: 2s}", "tracks[0].clips[1].start"},
		{"after 2D actions", "  - kind: actor\n    target: knight\n    clips:\n      - {start: 0s, duration: 1s, action: walk, toX: 10}\n  - kind: simulation", "tracks[1].kind"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := "version: 2\nkind: timeline\nlength: 70s\ntracks:\n" + tc.track + "\n"
			_, err := cutscene.Parse([]byte(source))
			if err == nil || !strings.Contains(err.Error(), tc.field) {
				t.Fatalf("Parse error = %v, want field %s", err, tc.field)
			}
		})
	}
}

func TestSimulationTrackRefusedByTimelinePlayer(t *testing.T) {
	c := mustParseCutscene(t, "version: 2\nkind: timeline\nlength: 1s\ntracks:\n  - kind: simulation\n    clips:\n      - {start: 0s, duration: 1s}\n")
	for _, tc := range []struct {
		name   string
		target cutscene.TimelineTarget
		msg    string
	}{
		{"2D scene", cutscene.TimelineTarget{Scene: floor1Scene(t)}, "cutscene: track 0 (simulation): simulation tracks are not valid in a 2D scene"},
		{"old scene version", cutscene.TimelineTarget{Doc: &sceneformat.SceneDoc{Version: 2, Layers: []sceneformat.LayerDoc{{Name: "world"}}}}, "cutscene: track 0 (simulation): simulation tracks require a version 4+ 3D scene, got scene version 2"},
		{"3D scene", cutscene.TimelineTarget{Scene3D: &cutscene.Scene3DTarget{Built: buildIKRig(t)}}, "cutscene: track 0 (simulation): TimelinePlayer does not play simulation tracks yet"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := cutscene.NewTimelinePlayer(c, tc.target)
			var fieldErr *cutscene.TimelineFieldError
			if !errors.As(err, &fieldErr) || fieldErr.Field != "tracks[0].kind" || err.Error() != tc.msg {
				t.Fatalf("NewTimelinePlayer error = %v, want %q on tracks[0].kind", err, tc.msg)
			}
		})
	}
}
