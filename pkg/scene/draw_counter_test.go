//go:build !release

package scene

import (
	"testing"

	"github.com/nsgo-dev/game/pkg/sprite"
	"github.com/nsgo-dev/game/pkg/tilemap"
	"github.com/nsgo-dev/nsgo/core"
)

func TestSceneDrawCounterPropagatesToTilemapsAndBatches(t *testing.T) {
	atlas := &sprite.Atlas{
		Image: core.ImageSource{URI: "actors.png", Size: core.Size{Width: 32, Height: 16}},
		Frames: map[string]sprite.Frame{
			"hero": {X: 0, Y: 0, W: 16, H: 16, Width: 16, Height: 16},
		},
	}
	ts := &tilemap.Tileset{
		Name:       "tiles",
		FirstGID:   1,
		Image:      core.ImageSource{URI: "tiles.png", Size: core.Size{Width: 32, Height: 16}},
		TileWidth:  16,
		TileHeight: 16,
		Columns:    2,
		TileCount:  2,
	}
	tm := tilemap.New(2, 1, 16, 16, ts)
	tm.SetAtlasBatching(true)
	tm.Layers = []tilemap.TileLayer{tilemap.NewTileLayer("ground", 2, 1, []uint32{1, 2})}

	s1 := sprite.NewSprite(atlas.Frames["hero"])
	s2 := sprite.NewSprite(atlas.Frames["hero"])
	s2.ScaleX = -1
	batch := &sprite.Batch{Atlas: atlas, Sprites: []*sprite.Sprite{&s1, &s2}}

	counter := &sprite.DrawCounter{}
	sc := NewScene(nil)
	sc.Stats = counter
	world := sc.AddLayer(NewLayer("world", SpaceWorld, 0))
	world.AddTilemap(tm)
	world.AddBatch(batch)

	var d core.Drawing
	sc.Draw(&d)

	// Tilemap: 1 atlas call (2 tiles). Batch: 1 lone + 1 mirror = 2 singles.
	if counter.AtlasCalls != 1 || counter.AtlasSprites != 2 || counter.SingleCalls != 2 {
		t.Fatalf("scene stats = %+v, want 1 atlas (2 sprites) + 2 singles", counter)
	}
	if counter.Reasons[sprite.BreakMirror] != 1 || counter.Reasons[sprite.BreakLone] != 1 {
		t.Fatalf("scene break reasons = %v, want mirror=1 lone=1", counter.Reasons)
	}
	// Item Stats must stay nil after Scene.Draw restores temporary attachment.
	if tm.Stats != nil || batch.Stats != nil {
		t.Fatal("Scene.Draw leaked temporary Stats onto child tilemap or batch")
	}
}

func TestSceneDrawCounterYSortAndRespectsItemStats(t *testing.T) {
	atlas := &sprite.Atlas{
		Image: core.ImageSource{URI: "actors.png", Size: core.Size{Width: 32, Height: 16}},
		Frames: map[string]sprite.Frame{
			"hero": {X: 0, Y: 0, W: 16, H: 16, Width: 16, Height: 16},
		},
	}
	ts := &tilemap.Tileset{
		Name:       "tiles",
		FirstGID:   1,
		Image:      core.ImageSource{URI: "tiles.png", Size: core.Size{Width: 32, Height: 16}},
		TileWidth:  16,
		TileHeight: 16,
		Columns:    2,
		TileCount:  2,
	}
	tm := tilemap.New(2, 1, 16, 16, ts)
	layer := tilemap.NewTileLayer("props", 2, 1, []uint32{1, 2})
	layer.YSort = true
	tm.Layers = []tilemap.TileLayer{layer}

	ownCounter := &sprite.DrawCounter{}
	sp := sprite.NewSprite(atlas.Frames["hero"])
	sp.Y = 100
	batch := &sprite.Batch{Atlas: atlas, Stats: ownCounter, Sprites: []*sprite.Sprite{&sp}}

	sceneCounter := &sprite.DrawCounter{}
	sc := NewScene(nil)
	sc.Stats = sceneCounter
	l := sc.AddLayer(NewLayer("ysort", SpaceWorld, 0))
	l.DepthSort = SortY
	l.AddTilemap(tm)
	l.AddBatch(batch)

	var d core.Drawing
	sc.Draw(&d)

	// Y-sorted tiles counted on sceneCounter (1 atlas of 2 tiles).
	if sceneCounter.AtlasCalls != 1 || sceneCounter.AtlasSprites != 2 {
		t.Fatalf("scene ysort stats = %+v, want 1 atlas of 2 tiles", sceneCounter)
	}
	// Batch had its own Stats, so its lone sprite counted on ownCounter, not sceneCounter.
	if ownCounter.SingleCalls != 1 || ownCounter.Reasons[sprite.BreakLone] != 1 {
		t.Fatalf("own batch stats = %+v, want 1 lone single", ownCounter)
	}
	if sceneCounter.SingleCalls != 0 {
		t.Fatalf("sceneCounter double-counted item with own Stats: %+v", sceneCounter)
	}
}
