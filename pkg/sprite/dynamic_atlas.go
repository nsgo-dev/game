package sprite

import (
	"bytes"
	"fmt"
	"image"
	"math"
	"slices"
	"sync/atomic"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	defaultDynamicPageSize    = 1024
	defaultDynamicMaxFrame    = 256
	defaultDynamicMemoryGroup = "dynamic_atlas"
)

var (
	nextDynamicAtlasID      atomic.Uint64
	nextDynamicEntryVersion atomic.Uint64
)

// MemoryReporter receives page allocation and release notifications from a DynamicAtlas.
// *gamedebug.MemoryTracker implements this interface directly.
type MemoryReporter interface {
	// TrackAtlasPage records or updates a dynamic atlas page's decoded byte footprint in group.
	TrackAtlasPage(group, name string, bytes int64)
	// UntrackAtlasPage removes a previously tracked dynamic atlas page from group.
	UntrackAtlasPage(group, name string)
}

// DynamicAtlasOptions configures a DynamicAtlas. Zero fields take sensible defaults.
type DynamicAtlasOptions struct {
	// PageSize is the width and height of each square atlas page in points (1024 when <= 0).
	PageSize int
	// MaxFrame is the largest source image width or height accepted into the atlas (min(256, PageSize) when <= 0).
	// Images larger than MaxFrame (or whose extruded block exceeds PageSize) are refused by Add and AddImage.
	MaxFrame int
	// Padding is the transparent gap in pixels kept between adjacent packed frames (clamped to >= 0).
	Padding int
	// Extrude is the number of pixels each frame's border is repeated outward to prevent texture bleeding (clamped to >= 0).
	Extrude int
	// Scale is the backing pixel scale (pixels per point) of each page's OffscreenImage (1 when <= 0).
	Scale float64
	// MaxPages limits the number of pages the atlas may allocate (<= 0 means unbounded).
	MaxPages int
	// Memory, when set, tracks each allocated page's decoded byte footprint and untracks pages on Release.
	// *gamedebug.MemoryTracker implements MemoryReporter directly.
	Memory MemoryReporter
	// MemoryGroup names the asset group reported to Memory ("dynamic_atlas" when empty).
	MemoryGroup string
}

// DynamicAtlas packs loose, downloaded, or procedurally generated images into shared OffscreenImage atlas pages at run time so sprites drawn from them batch into Drawing.DrawAtlas calls.
//
// Each page is exposed as an ordinary *Atlas via Atlas(i), so Batch, Animation, and scene objects use it unchanged. Adding or removing a frame invalidates only the page that changed. Placement is deterministic for a given sequence of Add and Remove calls.
type DynamicAtlas struct {
	id          uint64
	cx          *core.Scope
	pageSize    int
	maxFrame    int
	padding     int
	extrude     int
	scale       float64
	backingSize int
	pageBytes   int64
	maxPages    int
	memory      MemoryReporter
	memoryGroup string

	pages    []*dynamicPage
	entries  map[string]*dynamicEntry
	released bool
}

type dynamicPage struct {
	index     int
	packer    shelfPacker
	offscreen *core.OffscreenImage
	atlas     *Atlas
	entries   []*dynamicEntry
	memoryKey string
}

type dynamicEntry struct {
	name         string
	page         int
	blockX       int
	blockY       int
	frameX       int
	frameY       int
	w            int
	h            int
	reqW         int
	reqH         int
	extrude      int
	bakedExtrude bool
	src          core.ImageSource
	frame        Frame
}

// NewDynamicAtlas creates an empty runtime atlas owned by cx. When cx is non-nil, each allocated page is backed by a core.OffscreenImage whose lifetime is tied to cx; disposing cx automatically releases all pages and untracks them from Memory.
func NewDynamicAtlas(cx *core.Scope, opts DynamicAtlasOptions) *DynamicAtlas {
	pageSize := opts.PageSize
	if pageSize <= 0 {
		pageSize = defaultDynamicPageSize
	}
	maxFrame := opts.MaxFrame
	if maxFrame <= 0 {
		maxFrame = min(defaultDynamicMaxFrame, pageSize)
	}
	padding := max(opts.Padding, 0)
	extrude := max(opts.Extrude, 0)
	scale := opts.Scale
	if s32 := float32(scale); !(s32 > 0) || math.IsInf(float64(s32), 0) {
		scale = 1
	} else {
		scale = float64(s32)
	}
	maxPages := max(opts.MaxPages, 0)
	group := opts.MemoryGroup
	if group == "" {
		group = defaultDynamicMemoryGroup
	}
	backingF := math.Ceil(float64(core.Points(pageSize)) * scale)
	var backingSize int
	if !(backingF >= 1) || backingF > float64(math.MaxInt) {
		backingSize = max(pageSize, 1)
	} else {
		backingSize = int(backingF)
	}
	var pageBytes int64
	if int64(backingSize) <= math.MaxInt64/4 && int64(backingSize) <= (math.MaxInt64/4)/int64(backingSize) {
		pageBytes = int64(backingSize) * int64(backingSize) * 4
	} else {
		pageBytes = math.MaxInt64
	}

	d := &DynamicAtlas{
		id:          nextDynamicAtlasID.Add(1),
		cx:          cx,
		pageSize:    pageSize,
		maxFrame:    maxFrame,
		padding:     padding,
		extrude:     extrude,
		scale:       scale,
		backingSize: backingSize,
		pageBytes:   pageBytes,
		maxPages:    maxPages,
		memory:      opts.Memory,
		memoryGroup: group,
		entries:     make(map[string]*dynamicEntry),
	}
	if cx != nil {
		cx.Run(func() {
			cx.Cleanup(d.Release)
		})
	}
	return d
}

// Add packs src under name and returns its Frame and true, or (Frame{}, false) when name is empty, the atlas is released, src's dimensions cannot be determined or exceed MaxFrame / PageSize, or MaxPages prevents allocating another page.
//
// src may be a core.ImageSource with Pixels, encoded Data (with Size set or a registered Go image decoder), an Offscreen image, or a URI with Size set. Pixels are copied so later mutations to the caller's buffer do not alter the packed frame. Adding an existing name replaces it, updating the frame in place when its dimensions match.
func (d *DynamicAtlas) Add(name string, src core.ImageSource) (Frame, bool) {
	if d == nil || d.released || name == "" {
		return Frame{}, false
	}
	w, h, prepared, baked, ok := d.prepareSource(src)
	if !ok {
		return Frame{}, false
	}
	return d.insertPrepared(name, w, h, prepared, baked)
}

// AddImage packs a decoded image.Image under name and returns its Frame and true, or (Frame{}, false) when img is nil or empty, name is empty, the atlas is released, the image exceeds MaxFrame / PageSize, or MaxPages prevents allocating another page.
//
// Pixels are copied into premultiplied RGBA so later mutations to img do not alter the packed frame. Adding an existing name replaces it, updating the frame in place when its dimensions match.
func (d *DynamicAtlas) AddImage(name string, img image.Image) (Frame, bool) {
	if d == nil || d.released || name == "" || img == nil {
		return Frame{}, false
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if !d.canFitDimensions(w, h) {
		return Frame{}, false
	}
	rgba := copyPremulExtruded(img, d.extrude)
	prepared := core.ImageSource{
		Pixels:  rgba,
		Version: nextDynamicEntryVersion.Add(1),
		Size: core.Size{
			Width:  core.Points(rgba.Rect.Dx()),
			Height: core.Points(rgba.Rect.Dy()),
		},
	}
	return d.insertPrepared(name, w, h, prepared, true)
}

// Remove deletes the frame named name from its page, frees its rectangle for reuse (coalescing adjacent free spans), and invalidates only that page's OffscreenImage. It reports whether name was present.
func (d *DynamicAtlas) Remove(name string) bool {
	if d == nil || d.released || name == "" {
		return false
	}
	entry, ok := d.entries[name]
	if !ok {
		return false
	}
	delete(d.entries, name)
	p := d.pages[entry.page]
	delete(p.atlas.Frames, name)
	if idx := slices.Index(p.entries, entry); idx >= 0 {
		p.entries = slices.Delete(p.entries, idx, idx+1)
	}
	p.packer.free(entry.blockX, entry.blockY, entry.reqW, entry.reqH)
	p.invalidate()
	return true
}

// Frame looks up name across all pages and returns its Frame and true, or (Frame{}, false) when absent.
func (d *DynamicAtlas) Frame(name string) (Frame, bool) {
	if d == nil || name == "" {
		return Frame{}, false
	}
	entry, ok := d.entries[name]
	if !ok {
		return Frame{}, false
	}
	return entry.frame, true
}

// PageOf returns the zero-based page index holding name and true, or (-1, false) when absent.
func (d *DynamicAtlas) PageOf(name string) (int, bool) {
	if d == nil || name == "" {
		return -1, false
	}
	entry, ok := d.entries[name]
	if !ok {
		return -1, false
	}
	return entry.page, true
}

// Atlas returns the *Atlas for the zero-based page index, or nil when page is out of range. Its Image is synchronized with the page's retained OffscreenImage so batches, animations, and scene objects can use it directly.
func (d *DynamicAtlas) Atlas(page int) *Atlas {
	if d == nil || page < 0 || page >= len(d.pages) {
		return nil
	}
	p := d.pages[page]
	p.sync()
	return p.atlas
}

// PageCount returns the number of currently allocated atlas pages.
func (d *DynamicAtlas) PageCount() int {
	if d == nil {
		return 0
	}
	return len(d.pages)
}

// Len returns the total number of live packed frames across all pages.
func (d *DynamicAtlas) Len() int {
	if d == nil {
		return 0
	}
	return len(d.entries)
}

// MemoryBytes returns the total estimated decoded RGBA8 byte footprint of all currently allocated pages.
func (d *DynamicAtlas) MemoryBytes() int64 {
	if d == nil {
		return 0
	}
	return int64(len(d.pages)) * d.pageBytes
}

// Clear removes every packed frame and resets every allocated page's packer to empty without releasing the pages themselves, invalidating only pages that held frames.
func (d *DynamicAtlas) Clear() {
	if d == nil || d.released {
		return
	}
	clear(d.entries)
	for _, p := range d.pages {
		if len(p.entries) == 0 {
			continue
		}
		clear(p.entries)
		p.entries = p.entries[:0]
		clear(p.atlas.Frames)
		p.packer.reset()
		p.invalidate()
	}
}

// Release drops every page's OffscreenImage, removes all frames, and untracks every page from Memory. Calling Release more than once is safe.
func (d *DynamicAtlas) Release() {
	if d == nil || d.released {
		return
	}
	d.released = true
	clear(d.entries)
	for _, p := range d.pages {
		if p.offscreen != nil {
			p.offscreen.Release()
		}
		if d.memory != nil {
			d.memory.UntrackAtlasPage(d.memoryGroup, p.memoryKey)
		}
		clear(p.entries)
		p.entries = nil
		clear(p.atlas.Frames)
		p.atlas.Image = core.ImageSource{}
		p.atlas.refreshImage = nil
	}
	d.pages = nil
}

func positiveFiniteCeil(v core.Points) (int, bool) {
	f := float64(v)
	if !(f > 0) || math.IsInf(f, 0) || f > float64(math.MaxInt) {
		return 0, false
	}
	return int(math.Ceil(f)), true
}

func (d *DynamicAtlas) canFitDimensions(w, h int) bool {
	if w <= 0 || h <= 0 {
		return false
	}
	if w > d.maxFrame || h > d.maxFrame {
		return false
	}
	if d.extrude > d.pageSize/2 {
		return false
	}
	if w > d.pageSize-2*d.extrude || h > d.pageSize-2*d.extrude {
		return false
	}
	if d.padding > math.MaxInt-d.pageSize {
		return false
	}
	return true
}

func (d *DynamicAtlas) prepareSource(src core.ImageSource) (w, h int, prepared core.ImageSource, baked bool, ok bool) {
	if math.IsNaN(float64(src.Size.Width)) || math.IsNaN(float64(src.Size.Height)) ||
		math.IsInf(float64(src.Size.Width), 0) || math.IsInf(float64(src.Size.Height), 0) {
		return 0, 0, core.ImageSource{}, false, false
	}
	switch {
	case src.Pixels != nil:
		b := src.Pixels.Bounds()
		pw, ph := b.Dx(), b.Dy()
		if pw <= 0 || ph <= 0 {
			return 0, 0, core.ImageSource{}, false, false
		}
		if src.Size.Width > 0 && src.Size.Height > 0 &&
			(float32(pw) != float32(src.Size.Width) || float32(ph) != float32(src.Size.Height)) {
			var okW, okH bool
			w, okW = positiveFiniteCeil(src.Size.Width)
			h, okH = positiveFiniteCeil(src.Size.Height)
			if !okW || !okH || !d.canFitDimensions(w, h) {
				return 0, 0, core.ImageSource{}, false, false
			}
			rgba := copyPremulExtruded(src.Pixels, 0)
			return w, h, core.ImageSource{
				Pixels:  rgba,
				Version: nextDynamicEntryVersion.Add(1),
				Size:    src.Size,
			}, false, true
		}
		w, h = pw, ph
		if !d.canFitDimensions(w, h) {
			return 0, 0, core.ImageSource{}, false, false
		}
		rgba := copyPremulExtruded(src.Pixels, d.extrude)
		return w, h, core.ImageSource{
			Pixels:  rgba,
			Version: nextDynamicEntryVersion.Add(1),
			Size: core.Size{
				Width:  core.Points(rgba.Rect.Dx()),
				Height: core.Points(rgba.Rect.Dy()),
			},
		}, true, true

	case len(src.Data) > 0:
		if src.Size.Width > 0 && src.Size.Height > 0 {
			var okW, okH bool
			w, okW = positiveFiniteCeil(src.Size.Width)
			h, okH = positiveFiniteCeil(src.Size.Height)
			if !okW || !okH {
				return 0, 0, core.ImageSource{}, false, false
			}
		} else {
			cfg, _, err := image.DecodeConfig(bytes.NewReader(src.Data))
			if err != nil {
				return 0, 0, core.ImageSource{}, false, false
			}
			w, h = cfg.Width, cfg.Height
		}
		if !d.canFitDimensions(w, h) {
			return 0, 0, core.ImageSource{}, false, false
		}
		cloned := src
		cloned.Data = bytes.Clone(src.Data)
		return w, h, cloned, false, true

	case src.Offscreen != nil:
		for _, p := range d.pages {
			if p.offscreen != nil && p.offscreen.ID() == src.Offscreen.ID {
				return 0, 0, core.ImageSource{}, false, false
			}
		}
		sz := src.Size
		if sz.Width <= 0 || sz.Height <= 0 {
			sz = src.Offscreen.Size
		}
		var okW, okH bool
		w, okW = positiveFiniteCeil(sz.Width)
		h, okH = positiveFiniteCeil(sz.Height)
		if !okW || !okH || !d.canFitDimensions(w, h) {
			return 0, 0, core.ImageSource{}, false, false
		}
		return w, h, src, false, true

	case src.URI != "":
		var okW, okH bool
		w, okW = positiveFiniteCeil(src.Size.Width)
		h, okH = positiveFiniteCeil(src.Size.Height)
		if !okW || !okH || !d.canFitDimensions(w, h) {
			return 0, 0, core.ImageSource{}, false, false
		}
		return w, h, src, false, true

	default:
		return 0, 0, core.ImageSource{}, false, false
	}
}

func (d *DynamicAtlas) insertPrepared(name string, w, h int, src core.ImageSource, baked bool) (Frame, bool) {
	if existing, ok := d.entries[name]; ok {
		if existing.w == w && existing.h == h {
			existing.src = src
			existing.bakedExtrude = baked
			d.pages[existing.page].invalidate()
			return existing.frame, true
		}
	}

	reqW := w + 2*d.extrude + d.padding
	reqH := h + 2*d.extrude + d.padding

	// Try to place into an existing page first.
	var chosen *dynamicPage
	var bx, by int
	for _, p := range d.pages {
		if x, y, ok := p.packer.alloc(reqW, reqH); ok {
			chosen, bx, by = p, x, y
			break
		}
	}

	// If replacing an existing name of different size and no existing page fit,
	// check whether removing the old entry first frees space or whether a new page is allowed.
	var oldEntry *dynamicEntry
	if existing, ok := d.entries[name]; ok {
		oldEntry = existing
	}

	if chosen == nil && oldEntry != nil {
		// Temporarily test if freeing oldEntry makes room on its own page before allocating a new page
		// (or failing under MaxPages).
		oldPage := d.pages[oldEntry.page]
		savedShelves := cloneShelves(oldPage.packer.shelves)
		savedNextY := oldPage.packer.nextY
		oldPage.packer.free(oldEntry.blockX, oldEntry.blockY, oldEntry.reqW, oldEntry.reqH)
		if x, y, ok := oldPage.packer.alloc(reqW, reqH); ok {
			// Commit removal of oldEntry (slot already freed and reallocated).
			delete(d.entries, name)
			delete(oldPage.atlas.Frames, name)
			if idx := slices.Index(oldPage.entries, oldEntry); idx >= 0 {
				oldPage.entries = slices.Delete(oldPage.entries, idx, idx+1)
			}
			oldEntry = nil
			chosen, bx, by = oldPage, x, y
		} else {
			oldPage.packer.shelves = savedShelves
			oldPage.packer.nextY = savedNextY
		}
	}

	if chosen == nil {
		if d.maxPages > 0 && len(d.pages) >= d.maxPages {
			return Frame{}, false
		}
		p := d.newPage()
		x, y, ok := p.packer.alloc(reqW, reqH)
		if !ok {
			// Should be impossible after canFitDimensions, but stay safe.
			d.popUnusedPage(p)
			return Frame{}, false
		}
		chosen, bx, by = p, x, y
	}

	if oldEntry != nil {
		d.Remove(name)
	}

	fx := bx + d.extrude
	fy := by + d.extrude
	frame := Frame{
		Name:   name,
		X:      float32(fx),
		Y:      float32(fy),
		W:      float32(w),
		H:      float32(h),
		Width:  float32(w),
		Height: float32(h),
	}
	entry := &dynamicEntry{
		name:         name,
		page:         chosen.index,
		blockX:       bx,
		blockY:       by,
		frameX:       fx,
		frameY:       fy,
		w:            w,
		h:            h,
		reqW:         reqW,
		reqH:         reqH,
		extrude:      d.extrude,
		bakedExtrude: baked,
		src:          src,
		frame:        frame,
	}
	d.entries[name] = entry
	chosen.entries = append(chosen.entries, entry)
	chosen.atlas.Frames[name] = frame
	chosen.invalidate()
	return frame, true
}

func (d *DynamicAtlas) newPage() *dynamicPage {
	idx := len(d.pages)
	p := &dynamicPage{
		index:  idx,
		packer: newShelfPacker(d.pageSize+d.padding, d.pageSize+d.padding),
		atlas: &Atlas{
			PageWidth:  d.backingSize,
			PageHeight: d.backingSize,
			Frames:     make(map[string]Frame),
		},
		memoryKey: fmt.Sprintf("dynamic-atlas-%d/page-%d", d.id, idx),
	}
	if d.cx != nil {
		size := core.Size{
			Width:  core.Points(d.pageSize),
			Height: core.Points(d.pageSize),
		}
		d.cx.Run(func() {
			p.offscreen = d.cx.NewOffscreenImage(size, d.scale, p.draw)
		})
		p.atlas.refreshImage = p.offscreen.Source
	}
	d.pages = append(d.pages, p)
	if d.memory != nil {
		d.memory.TrackAtlasPage(d.memoryGroup, p.memoryKey, d.pageBytes)
	}
	return p
}

func (d *DynamicAtlas) popUnusedPage(p *dynamicPage) {
	if len(d.pages) == 0 || d.pages[len(d.pages)-1] != p {
		return
	}
	d.pages = d.pages[:len(d.pages)-1]
	if p.offscreen != nil {
		p.offscreen.Release()
	}
	if d.memory != nil {
		d.memory.UntrackAtlasPage(d.memoryGroup, p.memoryKey)
	}
}

func (p *dynamicPage) invalidate() {
	if p.offscreen != nil {
		p.offscreen.Invalidate()
	}
}

func (p *dynamicPage) sync() {
	if p.offscreen != nil {
		p.atlas.Image = p.offscreen.Source()
	}
}

func (p *dynamicPage) draw(d *core.Drawing) {
	for _, e := range p.entries {
		if e.bakedExtrude {
			d.DrawImage(e.src, float32(e.blockX), float32(e.blockY))
			continue
		}
		fx, fy := float32(e.frameX), float32(e.frameY)
		fw, fh := float32(e.w), float32(e.h)
		d.DrawImageFrom(e.src, 0, 0, fw, fh, fx, fy, fw, fh)
		if e.extrude <= 0 {
			continue
		}
		fe := float32(e.extrude)
		// Top and bottom edge strips.
		d.DrawImageFrom(e.src, 0, 0, fw, 1, fx, fy-fe, fw, fe)
		d.DrawImageFrom(e.src, 0, fh-1, fw, 1, fx, fy+fh, fw, fe)
		// Left and right edge strips.
		d.DrawImageFrom(e.src, 0, 0, 1, fh, fx-fe, fy, fe, fh)
		d.DrawImageFrom(e.src, fw-1, 0, 1, fh, fx+fw, fy, fe, fh)
		// Four corners.
		d.DrawImageFrom(e.src, 0, 0, 1, 1, fx-fe, fy-fe, fe, fe)
		d.DrawImageFrom(e.src, fw-1, 0, 1, 1, fx+fw, fy-fe, fe, fe)
		d.DrawImageFrom(e.src, 0, fh-1, 1, 1, fx-fe, fy+fh, fe, fe)
		d.DrawImageFrom(e.src, fw-1, fh-1, 1, 1, fx+fw, fy+fh, fe, fe)
	}
}

// copyPremulExtruded copies img into a fresh premultiplied *image.RGBA expanded
// by extrude pixels on every side, replicating border and corner pixels outward.
func copyPremulExtruded(img image.Image, extrude int) *image.RGBA {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	outW, outH := w+2*extrude, h+2*extrude
	dst := image.NewRGBA(image.Rect(0, 0, outW, outH))

	if rgba, ok := img.(*image.RGBA); ok {
		for y := range h {
			srcOff := rgba.PixOffset(b.Min.X, b.Min.Y+y)
			dstOff := dst.PixOffset(extrude, extrude+y)
			copy(dst.Pix[dstOff:dstOff+w*4], rgba.Pix[srcOff:srcOff+w*4])
		}
	} else {
		for y := range h {
			dstOff := dst.PixOffset(extrude, extrude+y)
			for x := range w {
				r16, g16, b16, a16 := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
				off := dstOff + x*4
				dst.Pix[off+0] = uint8(r16 >> 8)
				dst.Pix[off+1] = uint8(g16 >> 8)
				dst.Pix[off+2] = uint8(b16 >> 8)
				dst.Pix[off+3] = uint8(a16 >> 8)
			}
		}
	}

	if extrude <= 0 {
		return dst
	}

	// Replicate top and bottom inner rows outward.
	topSrc := dst.PixOffset(extrude, extrude)
	botSrc := dst.PixOffset(extrude, extrude+h-1)
	rowBytes := w * 4
	for e := 1; e <= extrude; e++ {
		topDst := dst.PixOffset(extrude, extrude-e)
		copy(dst.Pix[topDst:topDst+rowBytes], dst.Pix[topSrc:topSrc+rowBytes])
		botDst := dst.PixOffset(extrude, extrude+h-1+e)
		copy(dst.Pix[botDst:botDst+rowBytes], dst.Pix[botSrc:botSrc+rowBytes])
	}

	// Replicate leftmost and rightmost pixels across every row (which also fills all 4 corners).
	for y := range outH {
		leftSrc := dst.PixOffset(extrude, y)
		lr, lg, lb, la := dst.Pix[leftSrc], dst.Pix[leftSrc+1], dst.Pix[leftSrc+2], dst.Pix[leftSrc+3]
		for x := range extrude {
			off := dst.PixOffset(x, y)
			dst.Pix[off+0] = lr
			dst.Pix[off+1] = lg
			dst.Pix[off+2] = lb
			dst.Pix[off+3] = la
		}
		rightSrc := dst.PixOffset(extrude+w-1, y)
		rr, rg, rb, ra := dst.Pix[rightSrc], dst.Pix[rightSrc+1], dst.Pix[rightSrc+2], dst.Pix[rightSrc+3]
		for e := 1; e <= extrude; e++ {
			off := dst.PixOffset(extrude+w-1+e, y)
			dst.Pix[off+0] = rr
			dst.Pix[off+1] = rg
			dst.Pix[off+2] = rb
			dst.Pix[off+3] = ra
		}
	}
	return dst
}

// shelfPacker packs non-overlapping axis-aligned rectangles into a fixed-size bin
// using Best-Height-Fit shelves with free-span coalescing and empty-shelf merging/splitting.
type shelfPacker struct {
	binW, binH int
	nextY      int
	shelves    []shelf
}

type shelf struct {
	y      int
	height int
	live   int
	spans  []freeSpan
}

type freeSpan struct {
	x int
	w int
}

func newShelfPacker(binW, binH int) shelfPacker {
	return shelfPacker{binW: binW, binH: binH}
}

func (p *shelfPacker) reset() {
	p.nextY = 0
	p.shelves = p.shelves[:0]
}

func (p *shelfPacker) alloc(reqW, reqH int) (x, y int, ok bool) {
	if reqW <= 0 || reqH <= 0 || reqW > p.binW || reqH > p.binH {
		return 0, 0, false
	}

	bestTightIdx, bestTightSpan := -1, -1
	bestTightWaste := math.MaxInt
	bestAnyIdx, bestAnySpan := -1, -1
	bestAnyWaste := math.MaxInt
	firstEmptyIdx := -1

	for i := range p.shelves {
		s := &p.shelves[i]
		if s.height < reqH {
			continue
		}
		if s.live == 0 {
			if firstEmptyIdx < 0 {
				firstEmptyIdx = i
			}
			continue
		}
		spanIdx := -1
		for si, sp := range s.spans {
			if sp.w >= reqW {
				spanIdx = si
				break
			}
		}
		if spanIdx < 0 {
			continue
		}
		waste := s.height - reqH
		if waste <= reqH && waste < bestTightWaste {
			bestTightIdx, bestTightSpan, bestTightWaste = i, spanIdx, waste
		}
		if waste < bestAnyWaste {
			bestAnyIdx, bestAnySpan, bestAnyWaste = i, spanIdx, waste
		}
	}

	// 1. Best-height-fit live shelf without excessive vertical waste.
	if bestTightIdx >= 0 {
		return p.allocFromShelf(bestTightIdx, bestTightSpan, reqW)
	}

	// 2. Reuse a vacated middle shelf (splitting off excess height into a clean empty shelf).
	if firstEmptyIdx >= 0 {
		s := &p.shelves[firstEmptyIdx]
		sy := s.y
		remH := s.height - reqH
		s.height = reqH
		s.live = 1
		if p.binW > reqW {
			s.spans = []freeSpan{{x: reqW, w: p.binW - reqW}}
		} else {
			s.spans = nil
		}
		if remH > 0 {
			rem := shelf{
				y:      sy + reqH,
				height: remH,
				live:   0,
				spans:  []freeSpan{{x: 0, w: p.binW}},
			}
			p.shelves = slices.Insert(p.shelves, firstEmptyIdx+1, rem)
		}
		return 0, sy, true
	}

	// 3. Open a new shelf at the bottom if vertical space remains.
	if p.nextY+reqH <= p.binH {
		sy := p.nextY
		p.nextY += reqH
		var spans []freeSpan
		if p.binW > reqW {
			spans = []freeSpan{{x: reqW, w: p.binW - reqW}}
		}
		p.shelves = append(p.shelves, shelf{
			y:      sy,
			height: reqH,
			live:   1,
			spans:  spans,
		})
		return 0, sy, true
	}

	// 4. Fall back to any live shelf that can accommodate the rectangle.
	if bestAnyIdx >= 0 {
		return p.allocFromShelf(bestAnyIdx, bestAnySpan, reqW)
	}

	return 0, 0, false
}

func (p *shelfPacker) allocFromShelf(shelfIdx, spanIdx, reqW int) (x, y int, ok bool) {
	s := &p.shelves[shelfIdx]
	sp := s.spans[spanIdx]
	x, y = sp.x, s.y
	if sp.w == reqW {
		s.spans = slices.Delete(s.spans, spanIdx, spanIdx+1)
	} else {
		s.spans[spanIdx] = freeSpan{x: sp.x + reqW, w: sp.w - reqW}
	}
	s.live++
	return x, y, true
}

func (p *shelfPacker) free(x, y, reqW, reqH int) {
	_ = reqH
	idx := -1
	for i := range p.shelves {
		if p.shelves[i].y == y {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	s := &p.shelves[idx]
	insertSpan(&s.spans, freeSpan{x: x, w: reqW})
	if s.live > 0 {
		s.live--
	}
	if s.live == 0 {
		s.spans = []freeSpan{{x: 0, w: p.binW}}
		// Merge with next empty shelf.
		if idx+1 < len(p.shelves) && p.shelves[idx+1].live == 0 {
			p.shelves[idx].height += p.shelves[idx+1].height
			p.shelves = slices.Delete(p.shelves, idx+1, idx+2)
		}
		// Merge with previous empty shelf.
		if idx > 0 && p.shelves[idx-1].live == 0 {
			p.shelves[idx-1].height += p.shelves[idx].height
			p.shelves = slices.Delete(p.shelves, idx, idx+1)
		}
		// Reclaim any empty shelves at the bottom of the page.
		for n := len(p.shelves); n > 0 && p.shelves[n-1].live == 0; n = len(p.shelves) {
			p.nextY = p.shelves[n-1].y
			p.shelves = p.shelves[:n-1]
		}
	}
}

func insertSpan(spans *[]freeSpan, span freeSpan) {
	s := *spans
	pos := len(s)
	for i, cur := range s {
		if cur.x >= span.x {
			pos = i
			break
		}
	}
	s = slices.Insert(s, pos, span)
	// Coalesce with right neighbor.
	if pos+1 < len(s) && s[pos].x+s[pos].w == s[pos+1].x {
		s[pos].w += s[pos+1].w
		s = slices.Delete(s, pos+1, pos+2)
	}
	// Coalesce with left neighbor.
	if pos > 0 && s[pos-1].x+s[pos-1].w == s[pos].x {
		s[pos-1].w += s[pos].w
		s = slices.Delete(s, pos, pos+1)
	}
	*spans = s
}

func cloneShelves(src []shelf) []shelf {
	out := make([]shelf, len(src))
	for i, s := range src {
		s.spans = slices.Clone(s.spans)
		out[i] = s
	}
	return out
}
