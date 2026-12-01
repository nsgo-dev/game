//go:build !release

package sprite

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestDrawCounterMethodsAndReset(t *testing.T) {
	var nilCounter *DrawCounter
	nilCounter.Reset()
	nilCounter.Atlas(5)
	nilCounter.Single(BreakMirror)
	nilCounter.Layer()
	nilCounter.Break(BreakImageChange)
	if nilCounter.DrawCalls() != 0 || nilCounter.Sprites() != 0 || nilCounter.Batches() != 0 {
		t.Fatal("nil DrawCounter returned non-zero totals")
	}

	c := &DrawCounter{}
	c.Single(BreakMirror)
	c.Atlas(3)
	c.Layer()
	c.Break(BreakImageChange)
	if c.SingleCalls != 1 || c.AtlasCalls != 1 || c.AtlasSprites != 3 || c.LayerCalls != 1 {
		t.Fatalf("counts = %+v", c)
	}
	if c.DrawCalls() != 3 || c.Sprites() != 4 || c.Batches() != 1 {
		t.Fatalf("totals = (calls=%d sprites=%d batches=%d), want (3, 4, 1)", c.DrawCalls(), c.Sprites(), c.Batches())
	}
	if c.Reasons[BreakMirror] != 1 || c.Reasons[BreakImageChange] != 1 {
		t.Fatalf("reasons = %v", c.Reasons)
	}
	c.Reset()
	if c.SingleCalls != 0 || c.AtlasCalls != 0 || c.AtlasSprites != 0 || c.LayerCalls != 0 || len(c.Reasons) != 0 {
		t.Fatalf("not reset: %+v", c)
	}
}

func TestBatchDrawCounterPlainAndMirroredBatches(t *testing.T) {
	// 100 all-plain sprites -> one DrawAtlas call, 100 sprites, 0 singles, no breaks.
	plainSprites := make([]Sprite, 100)
	plainPtrs := make([]*Sprite, 100)
	for i := range plainSprites {
		plainSprites[i] = NewSprite(testSheet.Frames["hero"])
		plainSprites[i].X = float32(i * 4)
		plainPtrs[i] = &plainSprites[i]
	}
	counter := &DrawCounter{}
	batch := &Batch{Atlas: testSheet, Stats: counter, Sprites: plainPtrs}
	var d core.Drawing
	batch.Draw(&d)
	if counter.AtlasCalls != 1 || counter.AtlasSprites != 100 || counter.SingleCalls != 0 || len(counter.Reasons) != 0 {
		t.Fatalf("all-plain stats = %+v, want 1 atlas call of 100 sprites with no breaks", counter)
	}
	if counter.DrawCalls() != 1 || counter.Sprites() != 100 || counter.Batches() != 1 {
		t.Fatalf("all-plain totals = (calls=%d sprites=%d batches=%d), want (1, 100, 1)", counter.DrawCalls(), counter.Sprites(), counter.Batches())
	}

	// 100 mirrored sprites (ScaleX: -1) -> 100 singles with reason "mirror", 0 atlas calls.
	mirroredSprites := make([]Sprite, 100)
	mirroredPtrs := make([]*Sprite, 100)
	for i := range mirroredSprites {
		mirroredSprites[i] = NewSprite(testSheet.Frames["hero"])
		mirroredSprites[i].X = float32(i * 4)
		mirroredSprites[i].ScaleX = -1
		mirroredPtrs[i] = &mirroredSprites[i]
	}
	counter.Reset()
	d.Ops = d.Ops[:0]
	batch.Sprites = mirroredPtrs
	batch.Draw(&d)
	if counter.AtlasCalls != 0 || counter.SingleCalls != 100 || counter.Reasons[BreakMirror] != 100 || len(counter.Reasons) != 1 {
		t.Fatalf("all-mirrored stats = %+v, want 100 singles with mirror=100", counter)
	}

	// 100 alternating sprites where every second one faces left (ScaleX: -1) -> 100 singles (50 mirror, 50 lone), 0 atlas calls.
	altSprites := make([]Sprite, 100)
	altPtrs := make([]*Sprite, 100)
	for i := range altSprites {
		altSprites[i] = NewSprite(testSheet.Frames["hero"])
		altSprites[i].X = float32(i * 4)
		if i%2 == 1 {
			altSprites[i].ScaleX = -1
		}
		altPtrs[i] = &altSprites[i]
	}
	counter.Reset()
	d.Ops = d.Ops[:0]
	batch.Sprites = altPtrs
	batch.Draw(&d)
	if counter.AtlasCalls != 0 || counter.SingleCalls != 100 || counter.Reasons[BreakMirror] != 50 || counter.Reasons[BreakLone] != 50 {
		t.Fatalf("alternating-mirrored stats = %+v, want 100 singles (mirror=50, lone=50)", counter)
	}
}

func TestBatchDrawCounterAllSpriteBreakReasons(t *testing.T) {
	f := testSheet.Frames["hero"]

	sPlainA := NewSprite(f)
	sPlainB := NewSprite(f)
	sFadedA := NewSprite(f)
	sFadedA.Alpha = 0.5
	sFadedB := NewSprite(f)
	sFadedB.Alpha = 0.5

	sTint := NewSprite(f)
	sTint.Tint = core.RGB(0xff0000)

	sBlend := NewSprite(f)
	sBlend.Blend = core.CompositeLighter

	mask := RectMask(core.Bounds{Size: core.Size{Width: 16, Height: 16}})
	sMask := NewSprite(f)
	sMask.Mask = &mask

	fx := Effect{Flash: Flash{Color: core.RGB(0xffffff), Strength: 0.5}}
	sEffect := NewSprite(f)
	sEffect.Effect = &fx

	sMirror := NewSprite(f)
	sMirror.FlipX = true

	sUneven := NewSprite(f)
	sUneven.ScaleX = 2
	sUneven.ScaleY = 1

	sLone := NewSprite(f)

	counter := &DrawCounter{}
	batch := &Batch{
		Atlas: testSheet,
		Stats: counter,
		Sprites: []*Sprite{
			&sPlainA, &sPlainB,
			&sFadedA, &sFadedB,
			&sTint, &sBlend, &sMask, &sEffect, &sMirror, &sUneven,
			&sLone,
		},
	}
	var d core.Drawing
	batch.Draw(&d)

	if counter.AtlasCalls != 2 || counter.AtlasSprites != 4 {
		t.Fatalf("atlas = (%d calls, %d sprites), want (2, 4)", counter.AtlasCalls, counter.AtlasSprites)
	}
	if counter.SingleCalls != 7 {
		t.Fatalf("SingleCalls = %d, want 7", counter.SingleCalls)
	}
	wantReasons := map[string]int{
		BreakAlphaChange: 1,
		BreakTint:        1,
		BreakBlend:       1,
		BreakMask:        1,
		BreakEffect:      1,
		BreakMirror:      1,
		BreakUnevenScale: 1,
		BreakLone:        1,
	}
	for k, want := range wantReasons {
		if got := counter.Reasons[k]; got != want {
			t.Errorf("Reasons[%q] = %d, want %d (all=%v)", k, got, want, counter.Reasons)
		}
	}
}

func TestDrawCounterZeroAllocsPerFrame(t *testing.T) {
	f := testSheet.Frames["hero"]
	sprites := make([]Sprite, 20)
	ptrs := make([]*Sprite, 20)
	for i := range sprites {
		sprites[i] = NewSprite(f)
		sprites[i].X = float32(i * 4)
		switch i {
		case 3:
			sprites[i].ScaleX = -1
		case 7:
			sprites[i].Tint = core.RGB(0x00ff00)
		case 11:
			sprites[i].ScaleX = 2
		case 15:
			sprites[i].Alpha = 0.5
		}
		ptrs[i] = &sprites[i]
	}

	counter := &DrawCounter{}
	batch := &Batch{Atlas: testSheet, Stats: counter, Sprites: ptrs}
	var d core.Drawing

	// Warm up backing buffers and Reasons map capacity.
	batch.Draw(&d)

	// Measure pure counter accounting (Reset + Atlas + Single + Layer + Break) per frame.
	counterAllocs := testing.AllocsPerRun(100, func() {
		counter.Reset()
		counter.Atlas(50)
		counter.Single(BreakTint)
		counter.Single(BreakBlend)
		counter.Single(BreakMask)
		counter.Single(BreakEffect)
		counter.Single(BreakMirror)
		counter.Single(BreakUnevenScale)
		counter.Single(BreakLone)
		counter.Break(BreakAlphaChange)
		counter.Break(BreakImageChange)
		counter.Layer()
	})
	if counterAllocs != 0 {
		t.Fatalf("DrawCounter per-frame allocs = %v, want 0", counterAllocs)
	}

	// Measure Batch.Draw with Stats attached vs without Stats attached: Stats must add 0 allocs per frame.
	withStats := testing.AllocsPerRun(100, func() {
		counter.Reset()
		d.Ops = d.Ops[:0]
		batch.Draw(&d)
	})
	batch.Stats = nil
	withoutStats := testing.AllocsPerRun(100, func() {
		d.Ops = d.Ops[:0]
		batch.Draw(&d)
	})
	if withStats != withoutStats {
		t.Fatalf("Batch.Draw allocs with Stats = %v, without Stats = %v (want 0 extra allocs from DrawCounter)", withStats, withoutStats)
	}
}
