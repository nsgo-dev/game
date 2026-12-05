package cutscene

import (
	"strings"
	"testing"
)

func TestParentTrackContract(t *testing.T) {
	raw := "# yaml-language-server: $schema=https://nsgo.games/schemas/cutscene.v2.json\nversion: 2\nkind: timeline\nlength: 2s\ntracks:\n  - kind: parent\n    target: cup\n    clips:\n      - start: 0s\n        duration: 1s\n        pos: [0, 1, 0]\n        parent: hand\n        keepWorld: false\n"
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
	if string(out) != raw {
		t.Fatalf("round trip = %q, want %q", out, raw)
	}
	_, err = Parse([]byte(strings.Replace(raw, "        parent: hand\n", "", 1)))
	if err == nil || !strings.Contains(err.Error(), "parent") {
		t.Fatalf("expected parent error, got %v", err)
	}
	_, err = Parse([]byte(strings.Replace(raw, "        keepWorld: false\n", "        keepWorld: true\n", 1)))
	if err == nil || !strings.Contains(err.Error(), "keepWorld") {
		t.Fatalf("expected keepWorld error, got %v", err)
	}
}
