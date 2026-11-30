package sprite

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestDrawCounterReset(t *testing.T) {
	c := &DrawCounter{}
	c.single("mirror")
	c.atlas(3)
	if c.SingleCalls != 1 || c.AtlasCalls != 1 || c.AtlasSprites != 3 || c.Reasons["mirror"] != 1 {
		t.Fatalf("%+v", c)
	}
	c.Reset()
	if c.SingleCalls != 0 || c.AtlasCalls != 0 || c.AtlasSprites != 0 {
		t.Fatal("not reset")
	}
}

func TestBatchDrawCounterReportsAtlasAndBreakReasons(t *testing.T) {
	plainA := NewSprite(testSheet.Frames["hero"])
	plainB := NewSprite(testSheet.Frames["coin"])
	plainB.X = 20
	counter := &DrawCounter{}
	batch := &Batch{Atlas: testSheet, Stats: counter, Sprites: []*Sprite{&plainA, &plainB}}
	var d core.Drawing
	batch.Draw(&d)
	if counter.AtlasCalls != 1 || counter.AtlasSprites != 2 || counter.SingleCalls != 0 {
		t.Fatalf("plain stats = %+v", counter)
	}

	mirrored := NewSprite(testSheet.Frames["hero"])
	mirrored.FlipX = true
	counter.Reset()
	batch.Sprites = []*Sprite{&mirrored}
	batch.Draw(&d)
	if counter.SingleCalls != 1 || counter.Reasons["mirror"] != 1 {
		t.Fatalf("mirror stats = %+v", counter)
	}
}
