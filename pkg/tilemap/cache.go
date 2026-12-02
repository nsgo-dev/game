package tilemap

import (
	"cmp"
	"fmt"
	"image"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
)

// LayerCache holds a static tile layer baked into a premultiplied RGBA pixel buffer so DrawLayer can emit a single DrawImageFrom op.
type LayerCache struct {
	Pixels  *image.RGBA
	Source  core.ImageSource
	OriginX float32
	OriginY float32
	Width   float32
	Height  float32
	Dirty   bool
	Version uint64
}

// LayerCache returns the static cache entry for layerIndex, or nil if that layer has not been cached.
func (m *Tilemap) LayerCache(layerIndex int) *LayerCache {
	if m.caches == nil {
		return nil
	}
	return m.caches[layerIndex]
}

// InvalidateLayerCache marks any cached image for layerIndex dirty so subsequent Draw calls fall back to live tile drawing until recached.
// For sparse chunked layers, all loaded chunks in layerIndex are marked dirty.
func (m *Tilemap) InvalidateLayerCache(layerIndex int) {
	if layerIndex >= 0 && layerIndex < len(m.Layers) && m.Layers[layerIndex].IsChunked() {
		l := &m.Layers[layerIndex]
		if l.chunks != nil {
			for _, ch := range l.chunks.chunks {
				if ch != nil {
					ch.Dirty = true
					if ch.cache != nil {
						ch.cache.Dirty = true
					}
				}
			}
		}
		return
	}
	if m.caches == nil {
		return
	}
	if c, ok := m.caches[layerIndex]; ok && c != nil {
		c.Dirty = true
	}
}

// ClearLayerCache removes any cached image for layerIndex (or all per-chunk caches on a chunked layer).
func (m *Tilemap) ClearLayerCache(layerIndex int) {
	if layerIndex >= 0 && layerIndex < len(m.Layers) && m.Layers[layerIndex].IsChunked() {
		l := &m.Layers[layerIndex]
		if l.chunks != nil {
			for _, ch := range l.chunks.chunks {
				if ch != nil {
					ch.cache = nil
					ch.Dirty = true
				}
			}
		}
		return
	}
	if m.caches == nil {
		return
	}
	delete(m.caches, layerIndex)
}

// ChunkCache returns the static cache entry for coord in the chunked layer at layerIndex, or nil if absent or uncached.
func (m *Tilemap) ChunkCache(layerIndex int, coord ChunkCoord) *LayerCache {
	ch := m.ChunkAt(layerIndex, coord)
	if ch == nil {
		return nil
	}
	return ch.cache
}

// InvalidateChunkCache marks only the chunk at coord in layerIndex dirty without disturbing other chunks.
func (m *Tilemap) InvalidateChunkCache(layerIndex int, coord ChunkCoord) {
	ch := m.ChunkAt(layerIndex, coord)
	if ch == nil {
		return
	}
	ch.Dirty = true
	if ch.cache != nil {
		ch.cache.Dirty = true
	}
}

// ClearChunkCache removes the static cache for coord in layerIndex without affecting other chunks.
func (m *Tilemap) ClearChunkCache(layerIndex int, coord ChunkCoord) {
	ch := m.ChunkAt(layerIndex, coord)
	if ch == nil {
		return
	}
	ch.cache = nil
	ch.Dirty = true
}

// CacheStaticChunk bakes one loaded chunk of a sparse chunked layer into a premultiplied *image.RGBA buffer
// so Draw and DrawLayer draw that chunk in a single DrawImageFrom operation.
//
// If the chunk is empty (all GIDs are 0), any existing cache on that chunk is cleared and (nil, nil) is returned.
// Editing a tile inside another chunk never invalidates this chunk's cache.
func (m *Tilemap) CacheStaticChunk(layerIndex int, coord ChunkCoord, images map[string]image.Image) (*LayerCache, error) {
	if layerIndex < 0 || layerIndex >= len(m.Layers) {
		return nil, fmt.Errorf("tilemap: cache chunk: layer index %d out of range [0, %d)", layerIndex, len(m.Layers))
	}
	layer := &m.Layers[layerIndex]
	if !layer.IsChunked() {
		return nil, fmt.Errorf("tilemap: cache chunk: layer %d (%q) is not chunked", layerIndex, layer.Name)
	}
	if m.TileWidth <= 0 || m.TileHeight <= 0 {
		return nil, fmt.Errorf("tilemap: cache chunk: non-positive tile dimensions %gx%g", m.TileWidth, m.TileHeight)
	}
	ch := layer.Chunk(coord)
	if ch == nil {
		return nil, fmt.Errorf("tilemap: cache chunk: chunk (%d,%d) is not loaded in layer %d (%q)", coord.X, coord.Y, layerIndex, layer.Name)
	}

	size := ch.Size
	baseCol := coord.X * size
	baseRow := coord.Y * size

	type bakedTile struct {
		src        image.Image
		sx, sy     int
		sw, sh     int
		ox, oy     int
		dstX, dstY float32
		tw, th     float32
		flags      uint32
		tint       core.Color
		tinted     bool
		z          int
	}

	var tiles []bakedTile
	hasNonZeroZ := false
	hasBounds := false
	var minX, minY, maxX, maxY float64

	visitLocal := func(lc, lr int) error {
		idx := lr*size + lc
		if idx < 0 || idx >= len(ch.Tiles) {
			return nil
		}
		gid := ch.Tiles[idx]
		if gid == 0 {
			return nil
		}
		ts, localID := m.TilesetForGID(gid)
		if ts == nil {
			return nil
		}
		if ts.Animations != nil {
			if anim, ok := ts.Animations[localID]; ok && anim != nil && len(anim.Frames) > 0 {
				return fmt.Errorf("tilemap: cache chunk: layer %d (%q) chunk (%d,%d) contains animated tile %d", layerIndex, layer.Name, coord.X, coord.Y, gid&TileIDMask)
			}
		}
		imgSrc, sx, sy, sw, sh, ox, oy, tw, th, ok := ts.tileSource(localID)
		if !ok {
			return nil
		}
		col, row := baseCol+lc, baseRow+lr
		flags := gid & FlipMask
		var altTint core.Color
		var altTinted bool
		var altZ int
		var texOX, texOY float32
		if alt := layer.AltAt(col, row); alt > 0 {
			if a, ok := tileAlternativeFor(ts, localID, alt); ok {
				flags = composeFlipFlags(a.FlipFlags, flags)
				altTint, altTinted = a.Tint, a.Tinted
				altZ = a.Z
				texOX, texOY = a.TextureOriginX, a.TextureOriginY
			}
		}
		if isInvisibleTint(altTint, altTinted) {
			return nil
		}
		if altZ != 0 {
			hasNonZeroZ = true
		}
		srcImg := resolveTilesetImage(ts, imgSrc, images)
		if srcImg == nil {
			return fmt.Errorf("tilemap: cache chunk: missing image for tileset %q (URI %q)", ts.Name, imgSrc.URI)
		}
		tx, ty := m.tileOrigin(col, row)
		dstX := tx + ts.TileOffsetX + texOX
		dstY := ty + m.TileHeight - th + ts.TileOffsetY + texOY

		if !hasBounds {
			minX, minY = float64(dstX), float64(dstY)
			maxX, maxY = float64(dstX+tw), float64(dstY+th)
			hasBounds = true
		} else {
			minX = min(minX, float64(dstX))
			minY = min(minY, float64(dstY))
			maxX = max(maxX, float64(dstX+tw))
			maxY = max(maxY, float64(dstY+th))
		}
		tiles = append(tiles, bakedTile{
			src:    srcImg,
			sx:     int(math.Round(float64(sx))),
			sy:     int(math.Round(float64(sy))),
			sw:     int(math.Round(float64(sw))),
			sh:     int(math.Round(float64(sh))),
			ox:     int(math.Round(float64(ox))),
			oy:     int(math.Round(float64(oy))),
			dstX:   dstX,
			dstY:   dstY,
			tw:     tw,
			th:     th,
			flags:  flags,
			tint:   altTint,
			tinted: altTinted,
			z:      altZ,
		})
		return nil
	}

	for lr := range size {
		for lc := range size {
			if err := visitLocal(lc, lr); err != nil {
				return nil, err
			}
		}
	}

	if len(tiles) == 0 {
		ch.cache = nil
		ch.Dirty = false
		return nil, nil
	}
	if hasNonZeroZ {
		slices.SortStableFunc(tiles, func(a, b bakedTile) int {
			return cmp.Compare(a.z, b.z)
		})
	}

	originX := math.Floor(minX)
	originY := math.Floor(minY)
	pixelW := max(1, int(math.Ceil(maxX-originX)))
	pixelH := max(1, int(math.Ceil(maxY-originY)))

	rgba := image.NewRGBA(image.Rect(0, 0, pixelW, pixelH))
	for _, bt := range tiles {
		dx := int(math.Round(float64(bt.dstX) - originX))
		dy := int(math.Round(float64(bt.dstY) - originY))
		tw := int(math.Round(float64(bt.tw)))
		th := int(math.Round(float64(bt.th)))
		blitTileRGBA(rgba, bt.src, bt.sx, bt.sy, bt.sw, bt.sh, bt.ox, bt.oy, dx, dy, tw, th, bt.flags, bt.tint, bt.tinted)
	}

	var version uint64 = 1
	if ch.cache != nil {
		version = ch.cache.Version + 1
	}
	src := core.ImageSource{
		Pixels:  rgba,
		Version: version,
		Size:    core.Size{Width: core.Points(pixelW), Height: core.Points(pixelH)},
	}
	lc := &LayerCache{
		Pixels:  rgba,
		Source:  src,
		OriginX: float32(originX),
		OriginY: float32(originY),
		Width:   float32(pixelW),
		Height:  float32(pixelH),
		Dirty:   false,
		Version: version,
	}
	ch.cache = lc
	ch.Dirty = false
	return lc, nil
}

// CacheDirtyChunks bakes every dirty or uncached loaded chunk in the chunked layer at layerIndex
// (in deterministic (Y, X) order) and returns how many chunks were baked.
func (m *Tilemap) CacheDirtyChunks(layerIndex int, images map[string]image.Image) (int, error) {
	if layerIndex < 0 || layerIndex >= len(m.Layers) {
		return 0, fmt.Errorf("tilemap: cache dirty chunks: layer index %d out of range [0, %d)", layerIndex, len(m.Layers))
	}
	layer := &m.Layers[layerIndex]
	if !layer.IsChunked() {
		return 0, fmt.Errorf("tilemap: cache dirty chunks: layer %d (%q) is not chunked", layerIndex, layer.Name)
	}
	baked := 0
	for _, coord := range layer.ChunkCoords() {
		ch := layer.Chunk(coord)
		if ch == nil {
			continue
		}
		if !ch.Dirty && ch.cache != nil && !ch.cache.Dirty {
			continue
		}
		if ch.nonEmpty == 0 && !ch.Dirty {
			continue
		}
		if _, err := m.CacheStaticChunk(layerIndex, coord, images); err != nil {
			return baked, err
		}
		baked++
	}
	return baked, nil
}

func (m *Tilemap) layerCacheFor(layer *TileLayer) *LayerCache {
	if m.caches == nil || layer == nil {
		return nil
	}
	for i := range m.Layers {
		if &m.Layers[i] == layer {
			return m.caches[i]
		}
	}
	return nil
}

// CacheStaticLayer bakes a static (non-animated) tile layer into a premultiplied *image.RGBA buffer and attaches it to the map so Draw and DrawLayer draw the layer in a single DrawImageFrom operation.
//
// images maps tileset image URIs (with or without an "asset:" prefix) or tileset names to decoded image.Image pixel data; tilesets whose core.ImageSource.Pixels is already populated do not need an entry in images.
// Modifying the layer via SetTile or FillRect automatically marks the cache dirty.
func (m *Tilemap) CacheStaticLayer(layerIndex int, images map[string]image.Image) (*image.RGBA, core.ImageSource, error) {
	if layerIndex < 0 || layerIndex >= len(m.Layers) {
		return nil, core.ImageSource{}, fmt.Errorf("tilemap: cache: layer index %d out of range [0, %d)", layerIndex, len(m.Layers))
	}
	layer := &m.Layers[layerIndex]
	if layer.IsChunked() {
		return nil, core.ImageSource{}, fmt.Errorf("tilemap: cache: layer %d (%q) is chunked; use CacheStaticChunk or CacheDirtyChunks", layerIndex, layer.Name)
	}
	lw, lh := m.layerSize(layer)
	if lw <= 0 || lh <= 0 || m.TileWidth <= 0 || m.TileHeight <= 0 {
		return nil, core.ImageSource{}, fmt.Errorf("tilemap: cache: layer %d (%q) has non-positive dimensions", layerIndex, layer.Name)
	}

	// Validate no animated tiles exist in this layer and compute tight pixel bounds in layer-local space.
	base := m.projectedWorldBounds(lw, lh)
	minX := float64(base.Origin.X)
	minY := float64(base.Origin.Y)
	maxX := minX + float64(base.Size.Width)
	maxY := minY + float64(base.Size.Height)

	type bakedTile struct {
		src        image.Image
		sx, sy     int
		sw, sh     int
		ox, oy     int
		dstX, dstY float32
		tw, th     float32
		flags      uint32
		tint       core.Color
		tinted     bool
		z          int
	}

	var tiles []bakedTile
	hasNonZeroZ := false
	visitCell := func(col, row int) error {
		idx := row*lw + col
		if idx < 0 || idx >= len(layer.Data) {
			return nil
		}
		gid := layer.Data[idx]
		if gid == 0 {
			return nil
		}
		ts, localID := m.TilesetForGID(gid)
		if ts == nil {
			return nil
		}
		if ts.Animations != nil {
			if anim, ok := ts.Animations[localID]; ok && anim != nil && len(anim.Frames) > 0 {
				return fmt.Errorf("tilemap: cache: layer %d (%q) contains animated tile %d", layerIndex, layer.Name, gid&TileIDMask)
			}
		}
		imgSrc, sx, sy, sw, sh, ox, oy, tw, th, ok := ts.tileSource(localID)
		if !ok {
			return nil
		}
		flags := gid & FlipMask
		var altTint core.Color
		var altTinted bool
		var altZ int
		var texOX, texOY float32
		if alt := layer.AltAt(col, row); alt > 0 {
			if a, ok := tileAlternativeFor(ts, localID, alt); ok {
				flags = composeFlipFlags(a.FlipFlags, flags)
				altTint, altTinted = a.Tint, a.Tinted
				altZ = a.Z
				texOX, texOY = a.TextureOriginX, a.TextureOriginY
			}
		}
		if isInvisibleTint(altTint, altTinted) {
			return nil
		}
		if altZ != 0 {
			hasNonZeroZ = true
		}
		srcImg := resolveTilesetImage(ts, imgSrc, images)
		if srcImg == nil {
			return fmt.Errorf("tilemap: cache: missing image for tileset %q (URI %q)", ts.Name, imgSrc.URI)
		}
		tx, ty := m.tileOrigin(col, row)
		dstX := tx + ts.TileOffsetX + texOX
		dstY := ty + m.TileHeight - th + ts.TileOffsetY + texOY

		minX = min(minX, float64(dstX))
		minY = min(minY, float64(dstY))
		maxX = max(maxX, float64(dstX+tw))
		maxY = max(maxY, float64(dstY+th))

		tiles = append(tiles, bakedTile{
			src:    srcImg,
			sx:     int(math.Round(float64(sx))),
			sy:     int(math.Round(float64(sy))),
			sw:     int(math.Round(float64(sw))),
			sh:     int(math.Round(float64(sh))),
			ox:     int(math.Round(float64(ox))),
			oy:     int(math.Round(float64(oy))),
			dstX:   dstX,
			dstY:   dstY,
			tw:     tw,
			th:     th,
			flags:  flags,
			tint:   altTint,
			tinted: altTinted,
			z:      altZ,
		})
		return nil
	}

	// Collect tiles in painter's order matching DrawLayer.
	switch m.Orientation {
	case OrientationIsometric:
		for s := 0; s <= (lw-1)+(lh-1); s++ {
			c0 := max(0, s-(lh-1))
			c1 := min(lw-1, s)
			for col := c0; col <= c1; col++ {
				if err := visitCell(col, s-col); err != nil {
					return nil, core.ImageSource{}, err
				}
			}
		}
	case OrientationStaggered, OrientationHexagonal:
		if m.StaggerAxis == StaggerX {
			for row := range lh {
				for col := range lw {
					if !isStaggered(col, m.StaggerIndex) {
						if err := visitCell(col, row); err != nil {
							return nil, core.ImageSource{}, err
						}
					}
				}
				for col := range lw {
					if isStaggered(col, m.StaggerIndex) {
						if err := visitCell(col, row); err != nil {
							return nil, core.ImageSource{}, err
						}
					}
				}
			}
		} else {
			for row := range lh {
				for col := range lw {
					if err := visitCell(col, row); err != nil {
						return nil, core.ImageSource{}, err
					}
				}
			}
		}
	default:
		for row := range lh {
			for col := range lw {
				if err := visitCell(col, row); err != nil {
					return nil, core.ImageSource{}, err
				}
			}
		}
	}

	if hasNonZeroZ {
		slices.SortStableFunc(tiles, func(a, b bakedTile) int {
			return cmp.Compare(a.z, b.z)
		})
	}

	originX := math.Floor(minX)
	originY := math.Floor(minY)
	pixelW := max(1, int(math.Ceil(maxX-originX)))
	pixelH := max(1, int(math.Ceil(maxY-originY)))

	rgba := image.NewRGBA(image.Rect(0, 0, pixelW, pixelH))
	for _, bt := range tiles {
		dx := int(math.Round(float64(bt.dstX) - originX))
		dy := int(math.Round(float64(bt.dstY) - originY))
		tw := int(math.Round(float64(bt.tw)))
		th := int(math.Round(float64(bt.th)))
		blitTileRGBA(rgba, bt.src, bt.sx, bt.sy, bt.sw, bt.sh, bt.ox, bt.oy, dx, dy, tw, th, bt.flags, bt.tint, bt.tinted)
	}

	var version uint64 = 1
	if m.caches != nil {
		if prev, ok := m.caches[layerIndex]; ok && prev != nil {
			version = prev.Version + 1
		}
	} else {
		m.caches = make(map[int]*LayerCache)
	}

	src := core.ImageSource{
		Pixels:  rgba,
		Version: version,
		Size:    core.Size{Width: core.Points(pixelW), Height: core.Points(pixelH)},
	}
	m.caches[layerIndex] = &LayerCache{
		Pixels:  rgba,
		Source:  src,
		OriginX: float32(originX),
		OriginY: float32(originY),
		Width:   float32(pixelW),
		Height:  float32(pixelH),
		Dirty:   false,
		Version: version,
	}
	return rgba, src, nil
}

func resolveTilesetImage(ts *Tileset, imgSrc core.ImageSource, images map[string]image.Image) image.Image {
	if imgSrc.Pixels != nil {
		return imgSrc.Pixels
	}
	if len(images) == 0 {
		return nil
	}
	if imgSrc.URI != "" {
		if img, ok := images[imgSrc.URI]; ok && img != nil {
			return img
		}
		if trimmed, ok := strings.CutPrefix(imgSrc.URI, "asset:"); ok {
			if img, ok := images[trimmed]; ok && img != nil {
				return img
			}
		}
	}
	if ts.Name != "" {
		if img, ok := images[ts.Name]; ok && img != nil {
			return img
		}
	}
	return nil
}

// blitTileRGBA composites one tile (with optional Tiled flip/diagonal bits and alternative tint) onto premultiplied dst using Porter-Duff Over.
func blitTileRGBA(dst *image.RGBA, src image.Image, sx, sy, sw, sh, ox, oy, dx, dy, tw, th int, flags uint32, tint core.Color, tinted bool) {
	if sw <= 0 || sh <= 0 {
		return
	}
	if tw <= 0 {
		tw = sw
	}
	if th <= 0 {
		th = sh
	}
	srcBounds := src.Bounds()
	dstBounds := dst.Bounds()

	for py := range sh {
		srcY := srcBounds.Min.Y + sy + py
		if srcY < srcBounds.Min.Y || srcY >= srcBounds.Max.Y {
			continue
		}
		for px := range sw {
			srcX := srcBounds.Min.X + sx + px
			if srcX < srcBounds.Min.X || srcX >= srcBounds.Max.X {
				continue
			}
			sr, sg, sb, sa := src.At(srcX, srcY).RGBA()
			if sa == 0 {
				continue
			}
			sr, sg, sb, sa = applyTintRGBA(sr, sg, sb, sa, tint, tinted)
			if sa == 0 {
				continue
			}

			lx := ox + px
			ly := oy + py
			dw, dh := tw, th
			if flags&FlipDiagonal != 0 {
				lx, ly = ly, lx
				dw, dh = dh, dw
			}
			if flags&FlipHorizontal != 0 {
				lx = dw - 1 - lx
			}
			if flags&FlipVertical != 0 {
				ly = dh - 1 - ly
			}
			outX := dx + lx
			outY := dy + ly
			if outX < dstBounds.Min.X || outX >= dstBounds.Max.X || outY < dstBounds.Min.Y || outY >= dstBounds.Max.Y {
				continue
			}

			off := dst.PixOffset(outX, outY)
			if sa == 0xffff {
				dst.Pix[off+0] = uint8(sr >> 8)
				dst.Pix[off+1] = uint8(sg >> 8)
				dst.Pix[off+2] = uint8(sb >> 8)
				dst.Pix[off+3] = 255
				continue
			}
			invA := 0xffff - sa
			dr := uint32(dst.Pix[off+0]) * 0x101
			dg := uint32(dst.Pix[off+1]) * 0x101
			db := uint32(dst.Pix[off+2]) * 0x101
			da := uint32(dst.Pix[off+3]) * 0x101

			or := sr + (dr*invA+0x7fff)/0xffff
			og := sg + (dg*invA+0x7fff)/0xffff
			ob := sb + (db*invA+0x7fff)/0xffff
			oa := sa + (da*invA+0x7fff)/0xffff

			dst.Pix[off+0] = uint8(min(or, 0xffff) >> 8)
			dst.Pix[off+1] = uint8(min(og, 0xffff) >> 8)
			dst.Pix[off+2] = uint8(min(ob, 0xffff) >> 8)
			dst.Pix[off+3] = uint8(min(oa, 0xffff) >> 8)
		}
	}
}

func (m *Tilemap) drawCachedLayer(d *core.Drawing, layer *TileLayer, cache *LayerCache, cam *Camera, offX, offY float32) {
	dstX := offX + cache.OriginX
	dstY := offY + cache.OriginY
	sx, sy := float32(0), float32(0)
	sw, sh := cache.Width, cache.Height

	if cam != nil {
		vb := cam.VisibleBounds()
		if vb.Size.Width <= 0 || vb.Size.Height <= 0 {
			return
		}
		vx0 := float32(vb.Origin.X)
		vy0 := float32(vb.Origin.Y)
		vx1 := vx0 + float32(vb.Size.Width)
		vy1 := vy0 + float32(vb.Size.Height)

		ix0 := max(dstX, vx0)
		iy0 := max(dstY, vy0)
		ix1 := min(dstX+sw, vx1)
		iy1 := min(dstY+sh, vy1)
		if ix0 >= ix1 || iy0 >= iy1 {
			return
		}
		sx = ix0 - dstX
		sy = iy0 - dstY
		sw = ix1 - ix0
		sh = iy1 - iy0
		dstX = ix0
		dstY = iy0
	}

	m.recordLayer()
	if layer.Opacity < 1 {
		d.Save().SetAlpha(layer.Opacity)
		drawTileImage(d, cache.Source, layer.TintColor, layer.Tinted, sx, sy, sw, sh, dstX, dstY, sw, sh)
		d.Restore()
		return
	}
	drawTileImage(d, cache.Source, layer.TintColor, layer.Tinted, sx, sy, sw, sh, dstX, dstY, sw, sh)
}
