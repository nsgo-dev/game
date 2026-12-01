package assets

import (
	"math"
	"path"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
)

// WithAtlasScale configures Manager to consult fn when loading atlases and
// resolve reduced-scale variants (such as "actors@0.5x.json" and
// "actors@0.5x.png") whenever fn returns a scale in (0, 1). If the variant is
// not present (fs.ErrNotExist, core.ErrAssetNotFound, or HTTP 404), Manager
// falls back to the full atlas. A nil fn, or values <= 0, >= 1, or non-finite
// load the full atlas. Changing the scale returned by fn takes effect on the
// next group load; already-loaded atlases are not hot-swapped.
func WithAtlasScale(fn func() float32) Option {
	return func(m *Manager) {
		m.atlasScaleFn = fn
	}
}

// SetAtlasScale sets a fixed atlas scale in (0, 1] for future atlas loads,
// overriding any callback configured with WithAtlasScale. Values <= 0, >= 1,
// or non-finite load the full atlas. Changing the scale takes effect on the
// next group load; already-loaded atlases are not hot-swapped.
func (m *Manager) SetAtlasScale(scale float32) {
	if m == nil {
		return
	}
	var fn func() float32
	if validReducedAtlasScale(scale) {
		fn = func() float32 { return scale }
	}
	m.mu.Lock()
	m.atlasScaleFn = fn
	m.mu.Unlock()
}

func (m *Manager) effectiveAtlasScale() float32 {
	if m == nil {
		return 1
	}
	m.mu.Lock()
	fn := m.atlasScaleFn
	m.mu.Unlock()
	if fn == nil {
		return 1
	}
	s := fn()
	if validReducedAtlasScale(s) {
		return s
	}
	return 1
}

func validReducedAtlasScale(s float32) bool {
	return s > 0 && s < 1 && !math.IsNaN(float64(s)) && !math.IsInf(float64(s), 0)
}

func canScaleAtlasImage(img core.ImageSource) bool {
	return len(img.Data) == 0 && img.Pixels == nil && img.Offscreen == nil
}

func resolveScaledAtlas(jsonURI string, img core.ImageSource, scale float32) (string, core.ImageSource, bool) {
	if !validReducedAtlasScale(scale) || !canScaleAtlasImage(img) {
		return "", core.ImageSource{}, false
	}
	variantJSON := scaleAtlasURI(jsonURI, scale)
	if variantJSON == jsonURI {
		return "", core.ImageSource{}, false
	}
	variantImg := scaleAtlasImage(img, scale)
	if img.URI != "" && variantImg.URI == img.URI {
		return "", core.ImageSource{}, false
	}
	return variantJSON, variantImg, true
}

func scaleAtlasURI(uri string, scale float32) string {
	if uri == "" || !validReducedAtlasScale(scale) {
		return uri
	}
	prefix := ""
	rest := uri
	if cut, ok := strings.CutPrefix(uri, "asset:"); ok {
		prefix = "asset:"
		rest = cut
	} else if cut, ok := strings.CutPrefix(uri, "file://"); ok {
		prefix = "file://"
		rest = cut
	}
	querySuffix := ""
	if idx := strings.IndexAny(rest, "?#"); idx >= 0 {
		querySuffix = rest[idx:]
		rest = rest[:idx]
	}
	ext := path.Ext(rest)
	stem := strings.TrimSuffix(rest, ext)
	if hasAtlasScaleSuffix(path.Base(stem)) {
		return uri
	}
	suffix := "@" + strconv.FormatFloat(float64(scale), 'f', -1, 32) + "x"
	return prefix + stem + suffix + ext + querySuffix
}

func scaleAtlasImage(img core.ImageSource, scale float32) core.ImageSource {
	if img.URI == "" || !validReducedAtlasScale(scale) {
		return img
	}
	out := img
	out.URI = scaleAtlasURI(img.URI, scale)
	if out.URI != img.URI {
		out.Scales = 0
		out.Variants = nil
	}
	return out
}

func hasAtlasScaleSuffix(base string) bool {
	at := strings.LastIndexByte(base, '@')
	if at <= 0 || !strings.HasSuffix(base, "x") {
		return false
	}
	v, err := strconv.ParseFloat(base[at+1:len(base)-1], 32)
	return err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}
