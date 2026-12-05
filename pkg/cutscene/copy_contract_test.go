package cutscene

import (
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"strings"
	"testing"
	"time"
)

func TestCopyTrackContract(t *testing.T) {
	raw := "version: 2\nkind: timeline\nlength: 2s\ntracks:\n- kind: copy\n  target: lamp\n  clips:\n  - start: 0s\n    duration: 1s\n    target: cart\n    location: xz\n    mix: replace\n"
	c, err := Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if c.Tracks[0].Kind != TrackCopy || c.Tracks[0].Clips[0].Location != "xz" {
		t.Fatalf("copy fields not parsed: %#v", c.Tracks[0])
	}
	_, err = Parse([]byte(strings.Replace(raw, "    location: xz\n", "", 1)))
	if err == nil || !strings.Contains(err.Error(), "channel") {
		t.Fatalf("expected channel error, got %v", err)
	}
	for _, tc := range []struct{ name, field, value, want string }{
		{"bad axis", "location", "q", "invalid location axis"},
		{"duplicate axis", "rotation", "xx", "duplicate rotation axis"},
		{"offset without location", "offset", "[1, 0, 0]", "offset requires location"},
		{"bad mix", "mix", "multiply", "unknown mix"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := raw + ""
			s = strings.Replace(s, "    location: xz", "    location: xyz", 1)
			if tc.field == "location" || tc.field == "rotation" {
				s = strings.Replace(s, "    location: xyz", "    "+tc.field+": "+tc.value, 1)
			} else if tc.field == "mix" {
				s = strings.Replace(s, "    mix: replace", "    mix: "+tc.value, 1)
			} else {
				s = strings.Replace(s, "    location: xyz\n", "    scale: xyz\n", 1)
				s += "    " + tc.field + ": " + tc.value + "\n"
			}
			_, err := Parse([]byte(s))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}

func TestCopyTrackRuntimeRotationAndScale(t *testing.T) {
	target := &sceneformat.ObjectDoc{ID: "target", Rotation: 0.25}
	sx, sy := float32(2), float32(3)
	target.ScaleX, target.ScaleY = ptrFloat32(1), ptrFloat32(1)
	source := &sceneformat.ObjectDoc{ID: "source", Rotation: 1.25, ScaleX: &sx, ScaleY: &sy}
	p := &TimelinePlayer{docObjects: map[string]*sceneformat.ObjectDoc{"target": target, "source": source}, copyTracks: []*Track{{Target: "target", Clips: []Clip{{Start: 0, Duration: Duration(time.Second), Target: "source", Rotation: "z", Scale: "xy"}}}}}
	p.evalCopy2D(500 * time.Millisecond)
	if target.Rotation != 1.25 || *target.ScaleX != 2 || *target.ScaleY != 3 {
		t.Fatalf("copied pose = rotation %v scale %v,%v", target.Rotation, *target.ScaleX, *target.ScaleY)
	}
}
