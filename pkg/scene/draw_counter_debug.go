//go:build !release

package scene

import (
	"github.com/nsgo-dev/game/pkg/sprite"
	"github.com/nsgo-dev/game/pkg/tilemap"
	"github.com/nsgo-dev/nsgo/core"
)

func setYSortDrawerStats(dr *tilemap.YSortDrawer, stats *sprite.DrawCounter) {
	dr.Stats = stats
}

func drawTilemapWithStats(tm *tilemap.Tilemap, d *core.Drawing, cam *tilemap.Camera, stats *sprite.DrawCounter) {
	if stats != nil && tm.Stats == nil {
		tm.Stats = stats
		tm.Draw(d, cam)
		tm.Stats = nil
		return
	}
	tm.Draw(d, cam)
}

func drawTileLayerWithStats(tm *tilemap.Tilemap, d *core.Drawing, layer *tilemap.TileLayer, cam *tilemap.Camera, stats *sprite.DrawCounter) {
	if stats != nil && tm.Stats == nil {
		tm.Stats = stats
		tm.DrawLayer(d, layer, cam)
		tm.Stats = nil
		return
	}
	tm.DrawLayer(d, layer, cam)
}

func drawImageLayerWithStats(tm *tilemap.Tilemap, d *core.Drawing, layer *tilemap.ImageLayer, cam *tilemap.Camera, stats *sprite.DrawCounter) {
	if stats != nil && tm.Stats == nil {
		tm.Stats = stats
		tm.DrawImageLayer(d, layer, cam)
		tm.Stats = nil
		return
	}
	tm.DrawImageLayer(d, layer, cam)
}

func drawBatchWithStats(b *sprite.Batch, d *core.Drawing, stats *sprite.DrawCounter) {
	if stats != nil && b.Stats == nil {
		b.Stats = stats
		b.Draw(d)
		b.Stats = nil
		return
	}
	b.Draw(d)
}

func drawScratchBatchWithStats(scratch *sprite.Batch, d *core.Drawing, batchStats, sceneStats *sprite.DrawCounter) {
	if batchStats != nil {
		scratch.Stats = batchStats
	} else {
		scratch.Stats = sceneStats
	}
	scratch.Draw(d)
	scratch.Stats = nil
}
