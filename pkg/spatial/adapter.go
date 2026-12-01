package spatial

import (
	"github.com/nsgo-dev/game/pkg/spatial/index"
	"github.com/nsgo-dev/nsgo/core"
)

// IndexHash is the core-free spatial index exposed with NSGo geometry adapters.
// Use index.Hash directly in headless code; this wrapper keeps conversions at a
// rendering boundary while existing Hash and culling APIs remain unchanged.
type IndexHash[ID comparable] struct{ inner *index.Hash[ID] }

// NewIndexHash returns a float64 spatial hash backed by core-free geometry.
func NewIndexHash[ID comparable](cellSize float64) *IndexHash[ID] {
	return &IndexHash[ID]{inner: index.NewHash[ID](cellSize)}
}

// Insert adds an item after converting core geometry to float64.
func (h *IndexHash[ID]) Insert(id ID, b core.Bounds) {
	h.inner.Insert(id, index.Bounds{Origin: index.Point{X: float64(b.Origin.X), Y: float64(b.Origin.Y)}, Size: index.Size{Width: float64(b.Size.Width), Height: float64(b.Size.Height)}})
}

// Query returns IDs intersecting b.
func (h *IndexHash[ID]) Query(b core.Bounds, out []ID) []ID {
	return h.inner.Query(toIndexBounds(b), out)
}

func toIndexBounds(b core.Bounds) index.Bounds {
	return index.Bounds{Origin: index.Point{X: float64(b.Origin.X), Y: float64(b.Origin.Y)}, Size: index.Size{Width: float64(b.Size.Width), Height: float64(b.Size.Height)}}
}
