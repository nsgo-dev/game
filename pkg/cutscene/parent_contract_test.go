package cutscene_test

import (
	"testing"

	"github.com/nsgo-dev/game/internal/loaderrtest"
	"github.com/nsgo-dev/game/pkg/cutscene"
)

// parentContractYAML is in the form Encode writes, so a round trip reproduces it byte for byte.
const parentContractYAML = `# yaml-language-server: $schema=https://nsgo.games/schemas/cutscene.v2.json
version: 2
kind: timeline
length: 4s
tracks:
  - id: carry_cup
    kind: parent
    target: cup
    clips:
      - id: carry
        start: 1s
        duration: 1s
        hold: true
        parent: hand
      - id: place
        start: 2s
        duration: 2s
        pos: [0, 1, 0]
        euler: [0, 90, 0]
        parent: tray
        keepWorld: false
`

func TestParentTrackRoundTripsByteForByte(t *testing.T) {
	c, err := cutscene.Parse([]byte(parentContractYAML))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	tr := c.Tracks[0]
	if tr.Kind != cutscene.TrackParent || tr.Target != "cup" {
		t.Fatalf("track = %+v, want a parent track on cup", tr)
	}
	if cl := tr.Clips[0]; cl.Parent != "hand" || cl.KeepWorld != nil || !cl.Hold {
		t.Fatalf("clip 0 = %+v, want parent hand with keepWorld omitted and hold", cl)
	}
	if cl := tr.Clips[1]; cl.Parent != "tray" || cl.KeepWorld == nil || *cl.KeepWorld || cl.Pos == nil || cl.Euler == nil {
		t.Fatalf("clip 1 = %+v, want parent tray with keepWorld: false, pos and euler", cl)
	}
	out, err := cutscene.Encode(c)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if string(out) != parentContractYAML {
		t.Fatalf("round trip changed the file:\n%s\nwant:\n%s", out, parentContractYAML)
	}
	if !cutscene.IsBuiltinTrackKind(cutscene.TrackParent) {
		t.Fatal("parent is not a built-in track kind")
	}
}

func TestParseRefusesBadParentTracksWithPositions(t *testing.T) {
	const head = "version: 2\nkind: timeline\nlength: 2s\ntracks:\n"
	for _, tc := range []struct {
		name, body, field string
	}{
		{"blank target", "  - kind: parent\n    target: \" \"\n    clips:\n      - {start: 0s, duration: 1s, parent: hand}\n", "tracks[0].target"},
		{"missing parent", "  - kind: parent\n    target: cup\n    clips:\n      - {start: 0s, duration: 1s, hold: true}\n", "tracks[0].clips[0].parent"},
		{"blank parent", "  - kind: parent\n    target: cup\n    clips:\n      - {start: 0s, duration: 1s, parent: \" \"}\n", "tracks[0].clips[0].parent"},
		{"pos with keepWorld omitted", "  - kind: parent\n    target: cup\n    clips:\n      - {start: 0s, duration: 1s, parent: hand, pos: [0, 1, 0]}\n", "tracks[0].clips[0].pos"},
		{"euler with keepWorld true", "  - kind: parent\n    target: cup\n    clips:\n      - {start: 0s, duration: 1s, parent: hand, keepWorld: true, euler: [0, 90, 0]}\n", "tracks[0].clips[0].euler"},
		{"overlapping clips", "  - kind: parent\n    target: cup\n    clips:\n      - {start: 0s, duration: 1s, parent: hand}\n      - {start: 500ms, duration: 1s, parent: tray}\n", "tracks[0].clips[1].start"},
		{"ease", "  - kind: parent\n    target: cup\n    clips:\n      - {start: 0s, duration: 1s, parent: hand, easeIn: 200ms}\n", "tracks[0].clips[0]"},
		{"clip target", "  - kind: parent\n    target: cup\n    clips:\n      - {start: 0s, duration: 1s, parent: hand, target: tray}\n", "tracks[0].clips[0]"},
		{"copy fields", "  - kind: parent\n    target: cup\n    clips:\n      - {start: 0s, duration: 1s, parent: hand, location: xz}\n", "tracks[0].clips[0]"},
		{"parent on a camera clip", "  - kind: camera\n    clips:\n      - {start: 0s, duration: 1s, action: shot, pos: [0, 1, 5], parent: hand}\n", "tracks[0].clips[0]"},
		{"keepWorld on an animation clip", "  - kind: animation\n    target: cup\n    clips:\n      - {start: 0s, duration: 1s, animation: anims/spin.anim.yaml, keepWorld: false}\n", "tracks[0].clips[0]"},
		{"parent on an ik clip", "  - kind: ik\n    upper: hip\n    lower: knee\n    end: ankle\n    clips:\n      - {start: 0s, duration: 1s, target: goal, pole: [0, 0, 1], parent: hand}\n", "tracks[0].clips[0]"},
		{"mixed with 2D", "  - kind: actor\n    target: hero\n    clips:\n      - {start: 0s, duration: 1s, action: walk, toX: 1}\n  - kind: parent\n    target: cup\n", "tracks[1].kind"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(head + tc.body)
			_, err := cutscene.Parse(data)
			loaderrtest.ExpectField(t, err, "", data, tc.field)
		})
	}
}
