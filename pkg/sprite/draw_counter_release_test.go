//go:build release

package sprite

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestDrawCounterReleaseNoOp(t *testing.T) {
	c := &DrawCounter{}
	c.Atlas(10)
	c.Single(BreakMirror)
	c.Layer()
	c.Break(BreakImageChange)
	if c.AtlasCalls != 0 || c.AtlasSprites != 0 || c.SingleCalls != 0 || c.LayerCalls != 0 || len(c.Reasons) != 0 {
		t.Fatalf("DrawCounter recorded counts in release build: %+v", c)
	}
	if c.DrawCalls() != 0 || c.Sprites() != 0 || c.Batches() != 0 {
		t.Fatalf("DrawCounter returned non-zero totals in release build")
	}

	s1 := NewSprite(testSheet.Frames["hero"])
	s2 := NewSprite(testSheet.Frames["coin"])
	s2.ScaleX = -1
	batch := &Batch{Atlas: testSheet, Stats: c, Sprites: []*Sprite{&s1, &s2}}
	var d core.Drawing
	batch.Draw(&d)
	if c.AtlasCalls != 0 || c.SingleCalls != 0 || len(c.Reasons) != 0 {
		t.Fatalf("Batch.Draw recorded DrawCounter stats in release build: %+v", c)
	}
}
