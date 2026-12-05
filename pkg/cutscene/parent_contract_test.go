package cutscene

import (
	"strings"
	"testing"
)

func TestParentTrackContract(t *testing.T) {
	raw := "version: 2\nkind: timeline\nlength: 2s\ntracks:\n- kind: parent\n  target: cup\n  clips:\n  - start: 0s\n    duration: 1s\n    parent: hand\n    keepWorld: false\n    pos: [0, 1, 0]\n"
	c, err := Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if c.Tracks[0].Kind != TrackParent || c.Tracks[0].Clips[0].Parent != "hand" || c.Tracks[0].Clips[0].KeepWorld == nil || *c.Tracks[0].Clips[0].KeepWorld {
		t.Fatalf("parent fields not parsed: %#v", c.Tracks[0])
	}
	out, err := Encode(c)
	if err != nil {
		t.Fatal(err)
	}
	// Encode adds the standard schema header and uses its canonical indentation;
	// validate round-trip semantics rather than comparing presentation details.
	 c2, err := Parse(out)
	if err != nil {
		t.Fatalf("parse encoded parent track: %v", err)
	}
	if c2.Tracks[0].Target != "cup" || c2.Tracks[0].Clips[0].Parent != "hand" || c2.Tracks[0].Clips[0].KeepWorld == nil || *c2.Tracks[0].Clips[0].KeepWorld {
		t.Fatalf("encoded parent fields changed: %#v", c2.Tracks[0])
	}
	_, err = Parse([]byte(strings.Replace(raw, "    parent: hand\n", "", 1)))
	if err == nil || !strings.Contains(err.Error(), "parent") {
		t.Fatalf("expected parent error, got %v", err)
	}
	_, err = Parse([]byte(strings.Replace(raw, "    keepWorld: false\n", "    keepWorld: true\n", 1)))
	if err == nil || !strings.Contains(err.Error(), "keepWorld") {
		t.Fatalf("expected keepWorld error, got %v", err)
	}
}
