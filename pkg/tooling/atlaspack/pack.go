// Package atlaspack is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package atlaspack packs a folder of PNG images into sprite atlas pages and TexturePacker JSON-hash metadata that sprite.LoadAtlas reads directly.
package atlaspack

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	defaultName      = "atlas"
	defaultMaxWidth  = 2048
	defaultMaxHeight = 2048
	defaultScale     = 1
)

// Options controls how images are trimmed, padded, extruded and packed into atlas pages.
type Options struct {
	// Name is the base name for each page's PNG and JSON files ("atlas" when empty).
	Name string
	// Padding is the number of transparent pixels kept between adjacent frames.
	Padding int
	// Extrude is the number of pixels each frame's border is repeated outward to prevent texture bleeding.
	Extrude int
	// MaxWidth and MaxHeight limit each atlas page in pixels (2048 when 0).
	MaxWidth  int
	MaxHeight int
	// Scale is written to meta.scale so sprite.LoadAtlas converts pixels to points (1 when 0).
	Scale int
	// Trim removes transparent borders around each input image before packing.
	Trim bool
}

// DefaultOptions returns Options with the packer's defaults: 1px padding, no extrusion, 2048x2048 pages, scale 1 and trimming enabled.
func DefaultOptions() Options {
	return Options{
		Name:      defaultName,
		Padding:   1,
		Extrude:   0,
		MaxWidth:  defaultMaxWidth,
		MaxHeight: defaultMaxHeight,
		Scale:     defaultScale,
		Trim:      true,
	}
}

// Pivot is a frame's normalized pivot as fractions of its untrimmed source size: (0, 0) is top-left, (0.5, 0.5) is center, and (0.5, 1) is bottom-center.
type Pivot struct {
	X float64
	Y float64
}

// NineSlice holds a frame's unscaled nine-slice edge insets in source image pixels, written to meta.slices in the packed atlas JSON so sprite.LoadAtlas reads them into Atlas.Slices.
type NineSlice struct {
	Left   int
	Top    int
	Right  int
	Bottom int
}

// Input is one named image to pack into an atlas.
type Input struct {
	// Name is the frame name written to the atlas JSON, such as "hero.png" or "enemies/slime.png".
	Name string
	// Image is the source picture.
	Image image.Image
	// Pivot is the optional normalized pivot written into the frame's TexturePacker JSON pivot field; nil omits it so sprite.LoadAtlas uses (0, 0).
	Pivot *Pivot
	// NineSlice is the optional nine-slice edge insets in source image pixels written into meta.slices; inputs with NineSlice are kept untrimmed so the packed frame matches the source insets.
	NineSlice *NineSlice
	// Shapes are optional convex collision polygons in untrimmed frame pixel coordinates written to the frame's shapes field; empty omits it.
	Shapes []Polygon
	// Points are optional named image points (such as "muzzle" or "feet") in untrimmed frame pixel coordinates written to the frame's points field; empty omits it.
	Points map[string]Point
}

// Frame describes where one input image landed in a packed atlas page.
type Frame struct {
	// Name is the frame's key in the atlas JSON.
	Name string
	// Frame is the frame's pixel rectangle inside the atlas page image, excluding any extrusion or padding.
	Frame image.Rectangle
	// SpriteSourceSize is where the trimmed content sits inside the untrimmed source image.
	SpriteSourceSize image.Rectangle
	// SourceSize is the untrimmed source image's pixel dimensions.
	SourceSize image.Point
	// Trimmed reports whether transparent borders were removed from the source image.
	Trimmed bool
	// Page is the zero-based page index holding this frame.
	Page int
	// Pivot is the normalized frame pivot when set on the input, or nil when omitted.
	Pivot *Pivot
	// NineSlice is the nine-slice edge insets when set on the input, or nil when omitted.
	NineSlice *NineSlice
	// Shapes are the convex collision polygons in untrimmed frame pixel coordinates when set on the input.
	Shapes []Polygon
	// Points are the named image points in untrimmed frame pixel coordinates when set on the input.
	Points map[string]Point
}

// Page is one packed atlas image and its TexturePacker JSON-hash metadata.
type Page struct {
	// Index is the page's zero-based index.
	Index int
	// ImageName is the PNG file name written to meta.image (for example "atlas.png" or "atlas-0.png").
	ImageName string
	// JSONName is the JSON file name (for example "atlas.json" or "atlas-0.json").
	JSONName string
	// Image is the packed RGBA8888 atlas image.
	Image *image.NRGBA
	// JSON is the encoded TexturePacker JSON-hash metadata for this page.
	JSON []byte
	// Frames lists the frames packed onto this page, sorted by Name.
	Frames []Frame
}

// Result holds all atlas pages produced by PackDir or PackImages.
type Result struct {
	Pages []*Page
}

// Write writes every page's PNG image and JSON metadata into dir, creating dir if needed, and returns the paths written.
func (r *Result) Write(dir string) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("atlaspack: create output dir: %w", err)
	}
	var written []string
	for _, p := range r.Pages {
		imgPath := filepath.Join(dir, p.ImageName)
		if err := writePNG(imgPath, p.Image); err != nil {
			return nil, fmt.Errorf("atlaspack: write %s: %w", imgPath, err)
		}
		written = append(written, imgPath)

		jsonPath := filepath.Join(dir, p.JSONName)
		if err := os.WriteFile(jsonPath, p.JSON, 0o644); err != nil {
			return nil, fmt.Errorf("atlaspack: write %s: %w", jsonPath, err)
		}
		written = append(written, jsonPath)
	}
	return written, nil
}

// PackDir walks dir for PNG images in deterministic slash-separated relative path order and packs them with opts.
func PackDir(dir string, opts Options) (*Result, error) {
	relPaths, err := ScanDir(dir)
	if err != nil {
		return nil, err
	}
	inputs := make([]Input, 0, len(relPaths))
	for _, rel := range relPaths {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		img, err := readPNG(full)
		if err != nil {
			return nil, fmt.Errorf("atlaspack: decode %q: %w", rel, err)
		}
		inputs = append(inputs, Input{Name: rel, Image: img})
	}
	return PackImages(inputs, opts)
}

// ScanDir returns the PNG images PackDir packs from dir: the slash-separated paths relative to dir of every file with a .png extension in any letter case, sorted, skipping files and directories whose names start with a dot. It fails when dir is not a directory or holds no PNG image.
func ScanDir(dir string) ([]string, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("atlaspack: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("atlaspack: %q is not a directory", dir)
	}

	var relPaths []string
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if path != dir && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		if !strings.EqualFold(filepath.Ext(d.Name()), ".png") {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		relPaths = append(relPaths, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("atlaspack: walk %q: %w", dir, err)
	}
	slices.Sort(relPaths)
	if len(relPaths) == 0 {
		return nil, fmt.Errorf("atlaspack: no PNG files found in %q", dir)
	}
	return relPaths, nil
}

// PackImages trims and packs inputs into one or more atlas pages with opts.
func PackImages(inputs []Input, opts Options) (*Result, error) {
	cfg, err := normalizeOptions(opts)
	if err != nil {
		return nil, err
	}
	if len(inputs) == 0 {
		return nil, errors.New("atlaspack: no input images")
	}

	prepared := make([]preparedInput, 0, len(inputs))
	seen := make(map[string]struct{}, len(inputs))
	for i, in := range inputs {
		if in.Name == "" {
			return nil, fmt.Errorf("atlaspack: input %d has an empty name", i)
		}
		if _, dup := seen[in.Name]; dup {
			return nil, fmt.Errorf("atlaspack: duplicate input name %q", in.Name)
		}
		seen[in.Name] = struct{}{}
		if in.Image == nil {
			return nil, fmt.Errorf("atlaspack: input %q has a nil image", in.Name)
		}

		b := in.Image.Bounds()
		srcSize := b.Size()
		if srcSize.X <= 0 || srcSize.Y <= 0 {
			return nil, fmt.Errorf("atlaspack: input %q has empty bounds %v", in.Name, b)
		}

		var pivot *Pivot
		if in.Pivot != nil {
			if math.IsNaN(in.Pivot.X) || math.IsInf(in.Pivot.X, 0) || math.IsNaN(in.Pivot.Y) || math.IsInf(in.Pivot.Y, 0) {
				return nil, fmt.Errorf("atlaspack: input %q has non-finite pivot (%v, %v)", in.Name, in.Pivot.X, in.Pivot.Y)
			}
			px, py := in.Pivot.X, in.Pivot.Y
			if px == 0 {
				px = 0
			}
			if py == 0 {
				py = 0
			}
			pivot = &Pivot{X: px, Y: py}
		}

		var shapes []Polygon
		if len(in.Shapes) > 0 {
			shapes = make([]Polygon, len(in.Shapes))
			for si, poly := range in.Shapes {
				if len(poly) < minCollisionVertices {
					return nil, fmt.Errorf("atlaspack: input %q shape %d has %d vertices, want at least %d", in.Name, si, len(poly), minCollisionVertices)
				}
				cp := make(Polygon, len(poly))
				for vi, pt := range poly {
					if math.IsNaN(pt.X) || math.IsInf(pt.X, 0) || math.IsNaN(pt.Y) || math.IsInf(pt.Y, 0) {
						return nil, fmt.Errorf("atlaspack: input %q shape %d vertex %d (%v, %v) must be finite", in.Name, si, vi, pt.X, pt.Y)
					}
					cp[vi] = Point{X: roundCoord4(pt.X), Y: roundCoord4(pt.Y)}
				}
				shapes[si] = cp
			}
		}

		var points map[string]Point
		if len(in.Points) > 0 {
			points = make(map[string]Point, len(in.Points))
			for name, pt := range in.Points {
				if strings.TrimSpace(name) == "" {
					return nil, fmt.Errorf("atlaspack: input %q has an empty point name", in.Name)
				}
				if math.IsNaN(pt.X) || math.IsInf(pt.X, 0) || math.IsNaN(pt.Y) || math.IsInf(pt.Y, 0) {
					return nil, fmt.Errorf("atlaspack: input %q point %q (%v, %v) must be finite", in.Name, name, pt.X, pt.Y)
				}
				points[name] = Point{X: roundCoord4(pt.X), Y: roundCoord4(pt.Y)}
			}
		}

		var nineSlice *NineSlice
		if in.NineSlice != nil {
			ns := *in.NineSlice
			if ns.Left < 0 || ns.Top < 0 || ns.Right < 0 || ns.Bottom < 0 {
				return nil, fmt.Errorf("atlaspack: input %q nine-slice insets (%d, %d, %d, %d) must not be negative", in.Name, ns.Left, ns.Top, ns.Right, ns.Bottom)
			}
			if ns.Left == 0 && ns.Top == 0 && ns.Right == 0 && ns.Bottom == 0 {
				return nil, fmt.Errorf("atlaspack: input %q nine-slice must set at least one positive inset", in.Name)
			}
			if ns.Left >= srcSize.X || ns.Right >= srcSize.X-ns.Left {
				return nil, fmt.Errorf("atlaspack: input %q nine-slice left (%d) + right (%d) overlaps across %dpx width", in.Name, ns.Left, ns.Right, srcSize.X)
			}
			if ns.Top >= srcSize.Y || ns.Bottom >= srcSize.Y-ns.Top {
				return nil, fmt.Errorf("atlaspack: input %q nine-slice top (%d) + bottom (%d) overlaps across %dpx height", in.Name, ns.Top, ns.Bottom, srcSize.Y)
			}
			nineSlice = &ns
		}

		item := preparedInput{
			name:      in.Name,
			img:       in.Image,
			srcSize:   srcSize,
			trim:      image.Rect(0, 0, srcSize.X, srcSize.Y),
			pivot:     pivot,
			nineSlice: nineSlice,
			shapes:    shapes,
			points:    points,
		}
		if cfg.Trim && nineSlice == nil {
			trimRect, hasPixels := trimBounds(in.Image)
			if !hasPixels {
				item.trim = image.Rectangle{}
				item.trimmed = true
				item.empty = true
			} else {
				item.trim = trimRect
				item.trimmed = trimRect.Min.X > 0 || trimRect.Min.Y > 0 || trimRect.Dx() < srcSize.X || trimRect.Dy() < srcSize.Y
			}
		}

		if !item.empty {
			needW := item.trim.Dx() + 2*cfg.Extrude
			needH := item.trim.Dy() + 2*cfg.Extrude
			if needW > cfg.MaxWidth || needH > cfg.MaxHeight {
				return nil, fmt.Errorf("atlaspack: image %q (%dx%d with %dpx extrusion) exceeds max page size %dx%d",
					in.Name, item.trim.Dx(), item.trim.Dy(), cfg.Extrude, cfg.MaxWidth, cfg.MaxHeight)
			}
		}
		prepared = append(prepared, item)
	}

	// Sort deterministically by largest dimension, then area, then name for high packing density.
	slices.SortFunc(prepared, func(a, b preparedInput) int {
		aMax := max(a.trim.Dx(), a.trim.Dy())
		bMax := max(b.trim.Dx(), b.trim.Dy())
		if c := cmp.Compare(bMax, aMax); c != 0 {
			return c
		}
		if c := cmp.Compare(b.trim.Dx()*b.trim.Dy(), a.trim.Dx()*a.trim.Dy()); c != 0 {
			return c
		}
		return cmp.Compare(a.name, b.name)
	})

	type openPage struct {
		bin    *bin
		placed []placedItem
		maxX   int
		maxY   int
	}
	var pages []*openPage
	var emptyItems []preparedInput

	newPage := func() *openPage {
		// Adding Padding to the bin's bounds lets a single MaxWidth x MaxHeight sprite fit while keeping Padding pixels between adjacent sprites.
		p := &openPage{bin: newBin(cfg.MaxWidth+cfg.Padding, cfg.MaxHeight+cfg.Padding)}
		pages = append(pages, p)
		return p
	}

	for _, item := range prepared {
		if item.empty {
			emptyItems = append(emptyItems, item)
			continue
		}
		blockW := item.trim.Dx() + 2*cfg.Extrude
		blockH := item.trim.Dy() + 2*cfg.Extrude
		reqW := blockW + cfg.Padding
		reqH := blockH + cfg.Padding

		var chosen *openPage
		var pos image.Point
		for _, p := range pages {
			if pt, ok := p.bin.insert(reqW, reqH); ok {
				chosen = p
				pos = pt
				break
			}
		}
		if chosen == nil {
			chosen = newPage()
			var ok bool
			pos, ok = chosen.bin.insert(reqW, reqH)
			if !ok {
				return nil, fmt.Errorf("atlaspack: image %q could not fit in an empty %dx%d page", item.name, cfg.MaxWidth, cfg.MaxHeight)
			}
		}
		chosen.placed = append(chosen.placed, placedItem{item: item, blockPos: pos})
		chosen.maxX = max(chosen.maxX, pos.X+blockW)
		chosen.maxY = max(chosen.maxY, pos.Y+blockH)
	}

	if len(pages) == 0 {
		newPage()
	}
	for _, item := range emptyItems {
		pages[0].placed = append(pages[0].placed, placedItem{item: item})
	}

	res := &Result{Pages: make([]*Page, len(pages))}
	multi := len(pages) > 1
	for i, op := range pages {
		pageW := max(op.maxX, 1)
		pageH := max(op.maxY, 1)
		canvas := image.NewNRGBA(image.Rect(0, 0, pageW, pageH))

		frames := make([]Frame, 0, len(op.placed))
		for _, pl := range op.placed {
			var frameRect image.Rectangle
			if !pl.item.empty {
				dstPos := image.Pt(pl.blockPos.X+cfg.Extrude, pl.blockPos.Y+cfg.Extrude)
				srcMin := pl.item.img.Bounds().Min
				srcRect := pl.item.trim.Add(srcMin)
				blitWithExtrude(canvas, pl.item.img, srcRect, dstPos, cfg.Extrude)
				frameRect = image.Rect(dstPos.X, dstPos.Y, dstPos.X+pl.item.trim.Dx(), dstPos.Y+pl.item.trim.Dy())
			}
			frames = append(frames, Frame{
				Name:             pl.item.name,
				Frame:            frameRect,
				SpriteSourceSize: pl.item.trim,
				SourceSize:       pl.item.srcSize,
				Trimmed:          pl.item.trimmed,
				Page:             i,
				Pivot:            pl.item.pivot,
				NineSlice:        pl.item.nineSlice,
				Shapes:           pl.item.shapes,
				Points:           pl.item.points,
			})
		}
		slices.SortFunc(frames, func(a, b Frame) int { return cmp.Compare(a.Name, b.Name) })

		imgName := cfg.Name + ".png"
		jsonName := cfg.Name + ".json"
		if multi {
			imgName = fmt.Sprintf("%s-%d.png", cfg.Name, i)
			jsonName = fmt.Sprintf("%s-%d.json", cfg.Name, i)
		}

		data, err := encodeAtlasJSON(imgName, image.Pt(pageW, pageH), cfg.Scale, frames)
		if err != nil {
			return nil, fmt.Errorf("atlaspack: encode metadata for %s: %w", jsonName, err)
		}
		res.Pages[i] = &Page{
			Index:     i,
			ImageName: imgName,
			JSONName:  jsonName,
			Image:     canvas,
			JSON:      data,
			Frames:    frames,
		}
	}
	return res, nil
}

type preparedInput struct {
	name      string
	img       image.Image
	srcSize   image.Point
	trim      image.Rectangle
	trimmed   bool
	empty     bool
	pivot     *Pivot
	nineSlice *NineSlice
	shapes    []Polygon
	points    map[string]Point
}

type placedItem struct {
	item     preparedInput
	blockPos image.Point
}

func normalizeOptions(opts Options) (Options, error) {
	if opts.Padding < 0 {
		return Options{}, fmt.Errorf("atlaspack: padding %d must be non-negative", opts.Padding)
	}
	if opts.Extrude < 0 {
		return Options{}, fmt.Errorf("atlaspack: extrude %d must be non-negative", opts.Extrude)
	}
	if opts.MaxWidth < 0 {
		return Options{}, fmt.Errorf("atlaspack: max width %d must be positive", opts.MaxWidth)
	}
	if opts.MaxHeight < 0 {
		return Options{}, fmt.Errorf("atlaspack: max height %d must be positive", opts.MaxHeight)
	}
	if opts.Scale < 0 {
		return Options{}, fmt.Errorf("atlaspack: scale %d must be positive", opts.Scale)
	}
	if opts.Name == "" {
		opts.Name = defaultName
	}
	if opts.MaxWidth == 0 {
		opts.MaxWidth = defaultMaxWidth
	}
	if opts.MaxHeight == 0 {
		opts.MaxHeight = defaultMaxHeight
	}
	if opts.Scale == 0 {
		opts.Scale = defaultScale
	}
	return opts, nil
}

// trimBounds returns the tightest non-transparent rectangle relative to img.Bounds().Min, or false if every pixel has zero alpha.
func trimBounds(img image.Image) (image.Rectangle, bool) {
	b := img.Bounds()
	minX, minY := b.Max.X, b.Max.Y
	maxX, maxY := b.Min.X-1, b.Min.Y-1

	switch m := img.(type) {
	case *image.NRGBA:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			row := (y - m.Rect.Min.Y) * m.Stride
			for x := b.Min.X; x < b.Max.X; x++ {
				if m.Pix[row+(x-m.Rect.Min.X)*4+3] != 0 {
					minX = min(minX, x)
					minY = min(minY, y)
					maxX = max(maxX, x)
					maxY = max(maxY, y)
				}
			}
		}
	case *image.RGBA:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			row := (y - m.Rect.Min.Y) * m.Stride
			for x := b.Min.X; x < b.Max.X; x++ {
				if m.Pix[row+(x-m.Rect.Min.X)*4+3] != 0 {
					minX = min(minX, x)
					minY = min(minY, y)
					maxX = max(maxX, x)
					maxY = max(maxY, y)
				}
			}
		}
	default:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if _, _, _, a := img.At(x, y).RGBA(); a != 0 {
					minX = min(minX, x)
					minY = min(minY, y)
					maxX = max(maxX, x)
					maxY = max(maxY, y)
				}
			}
		}
	}

	if maxX < minX || maxY < minY {
		return image.Rectangle{}, false
	}
	return image.Rect(minX-b.Min.X, minY-b.Min.Y, maxX+1-b.Min.X, maxY+1-b.Min.Y), true
}

// blitWithExtrude copies srcRect from src to dstPos in dst without premultiplying alpha, then repeats the outer edge pixels by extrude pixels on all sides.
func blitWithExtrude(dst *image.NRGBA, src image.Image, srcRect image.Rectangle, dstPos image.Point, extrude int) {
	w, h := srcRect.Dx(), srcRect.Dy()
	if w <= 0 || h <= 0 {
		return
	}

	if m, ok := src.(*image.NRGBA); ok {
		for y := range h {
			srcOff := m.PixOffset(srcRect.Min.X, srcRect.Min.Y+y)
			dstOff := dst.PixOffset(dstPos.X, dstPos.Y+y)
			copy(dst.Pix[dstOff:dstOff+w*4], m.Pix[srcOff:srcOff+w*4])
		}
	} else {
		for y := range h {
			for x := range w {
				c := color.NRGBAModel.Convert(src.At(srcRect.Min.X+x, srcRect.Min.Y+y)).(color.NRGBA)
				dst.SetNRGBA(dstPos.X+x, dstPos.Y+y, c)
			}
		}
	}

	if extrude <= 0 {
		return
	}

	for x := range w {
		top := dst.NRGBAAt(dstPos.X+x, dstPos.Y)
		bot := dst.NRGBAAt(dstPos.X+x, dstPos.Y+h-1)
		for e := 1; e <= extrude; e++ {
			dst.SetNRGBA(dstPos.X+x, dstPos.Y-e, top)
			dst.SetNRGBA(dstPos.X+x, dstPos.Y+h-1+e, bot)
		}
	}
	for y := range h {
		left := dst.NRGBAAt(dstPos.X, dstPos.Y+y)
		right := dst.NRGBAAt(dstPos.X+w-1, dstPos.Y+y)
		for e := 1; e <= extrude; e++ {
			dst.SetNRGBA(dstPos.X-e, dstPos.Y+y, left)
			dst.SetNRGBA(dstPos.X+w-1+e, dstPos.Y+y, right)
		}
	}

	tl := dst.NRGBAAt(dstPos.X, dstPos.Y)
	tr := dst.NRGBAAt(dstPos.X+w-1, dstPos.Y)
	bl := dst.NRGBAAt(dstPos.X, dstPos.Y+h-1)
	br := dst.NRGBAAt(dstPos.X+w-1, dstPos.Y+h-1)
	for ey := 1; ey <= extrude; ey++ {
		for ex := 1; ex <= extrude; ex++ {
			dst.SetNRGBA(dstPos.X-ex, dstPos.Y-ey, tl)
			dst.SetNRGBA(dstPos.X+w-1+ex, dstPos.Y-ey, tr)
			dst.SetNRGBA(dstPos.X-ex, dstPos.Y+h-1+ey, bl)
			dst.SetNRGBA(dstPos.X+w-1+ex, dstPos.Y+h-1+ey, br)
		}
	}
}

type jsonAtlas struct {
	Frames map[string]jsonFrame `json:"frames"`
	Meta   jsonMeta             `json:"meta"`
}

type jsonFrame struct {
	Frame            jsonRect         `json:"frame"`
	Rotated          bool             `json:"rotated"`
	Trimmed          bool             `json:"trimmed"`
	SpriteSourceSize jsonRect         `json:"spriteSourceSize"`
	SourceSize       jsonSize         `json:"sourceSize"`
	Pivot            *jsonPivot       `json:"pivot,omitempty"`
	Shapes           []Polygon        `json:"shapes,omitempty"`
	Points           map[string]Point `json:"points,omitempty"`
}

type jsonPivot struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type jsonRect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

type jsonSize struct {
	W int `json:"w"`
	H int `json:"h"`
}

type jsonMeta struct {
	App     string      `json:"app"`
	Version string      `json:"version"`
	Image   string      `json:"image"`
	Format  string      `json:"format"`
	Size    jsonSize    `json:"size"`
	Scale   string      `json:"scale"`
	Slices  []jsonSlice `json:"slices,omitempty"`
}

type jsonSlice struct {
	Name string         `json:"name"`
	Keys []jsonSliceKey `json:"keys"`
}

type jsonSliceKey struct {
	Frame  int       `json:"frame"`
	Bounds jsonRect  `json:"bounds"`
	Center *jsonRect `json:"center,omitempty"`
}

func encodeAtlasJSON(imageName string, size image.Point, scale int, frames []Frame) ([]byte, error) {
	doc := jsonAtlas{
		Frames: make(map[string]jsonFrame, len(frames)),
		Meta: jsonMeta{
			App:     "game pack",
			Version: "1",
			Image:   imageName,
			Format:  "RGBA8888",
			Size:    jsonSize{W: size.X, H: size.Y},
			Scale:   strconv.Itoa(scale),
		},
	}
	for _, f := range frames {
		var jp *jsonPivot
		if f.Pivot != nil {
			jp = &jsonPivot{X: f.Pivot.X, Y: f.Pivot.Y}
		}
		doc.Frames[f.Name] = jsonFrame{
			Frame: jsonRect{
				X: f.Frame.Min.X,
				Y: f.Frame.Min.Y,
				W: f.Frame.Dx(),
				H: f.Frame.Dy(),
			},
			Rotated: false,
			Trimmed: f.Trimmed,
			SpriteSourceSize: jsonRect{
				X: f.SpriteSourceSize.Min.X,
				Y: f.SpriteSourceSize.Min.Y,
				W: f.SpriteSourceSize.Dx(),
				H: f.SpriteSourceSize.Dy(),
			},
			SourceSize: jsonSize{
				W: f.SourceSize.X,
				H: f.SourceSize.Y,
			},
			Pivot:  jp,
			Shapes: f.Shapes,
			Points: f.Points,
		}
		if f.NineSlice != nil {
			ns := f.NineSlice
			doc.Meta.Slices = append(doc.Meta.Slices, jsonSlice{
				Name: f.Name,
				Keys: []jsonSliceKey{{
					Frame:  0,
					Bounds: jsonRect{X: 0, Y: 0, W: f.SourceSize.X, H: f.SourceSize.Y},
					Center: &jsonRect{
						X: ns.Left,
						Y: ns.Top,
						W: f.SourceSize.X - ns.Left - ns.Right,
						H: f.SourceSize.Y - ns.Top - ns.Bottom,
					},
				}},
			})
		}
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func readPNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return png.Decode(f)
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
