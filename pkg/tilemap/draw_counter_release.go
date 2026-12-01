//go:build release

package tilemap

import "github.com/nsgo-dev/nsgo/core"

func (*Tilemap) syncDrawerStats()                              {}
func (*Tilemap) recordLayer()                                  {}
func (*Tilemap) recordPlacedTile(core.Color, bool, uint32)     {}
func (*YSortDrawer) recordSingleTile(core.Color, bool, uint32) {}
func (*YSortDrawer) recordBreak(string)                        {}
func (*YSortDrawer) recordLone()                               {}
func (*YSortDrawer) recordAtlas(int)                           {}
