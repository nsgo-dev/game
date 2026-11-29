package render3d

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/nsgo/core"
)

// ErrInvalidBillboard is wrapped by errors returned for malformed billboard instances.
var ErrInvalidBillboard = errors.New("render3d: invalid billboard")

// BillboardAlphaMode controls billboard alpha composition.
type BillboardAlphaMode uint8

const (
	// BillboardBlend alpha-blends the quad over what is behind it.
	BillboardBlend BillboardAlphaMode = iota
	// BillboardCutout discards fragments whose alpha is below AlphaCutoff and draws the rest opaque.
	BillboardCutout
	// BillboardHash keeps or discards each fragment by comparing its alpha with a stable per-pixel threshold.
	BillboardHash
)

// BillboardInstance is one camera-facing textured quad.
type BillboardInstance struct {
	Center                                    math3d.Vec3
	Size                                      math3d.Vec2
	Pivot                                     math3d.Vec2
	Rotation                                  float32
	UVRect                                    [4]float32
	Color                                     core.Color
	AlphaMode                                 BillboardAlphaMode
	AlphaCutoff                               float32
	Shaded, DepthTest, DoubleSided, FixedSize bool
}

// BillboardBatch groups billboard instances for one depth-tested draw.
type BillboardBatch struct{ Instances []BillboardInstance }

// Validate checks billboard geometry, UVs and alpha controls.
func (b BillboardBatch) Validate() error {
	for i, v := range b.Instances {
		if !finite(v.Center.X) || !finite(v.Center.Y) || !finite(v.Center.Z) || !finite(v.Size.X) || !finite(v.Size.Y) || v.Size.X < 0 || v.Size.Y < 0 || !finite(v.Pivot.X) || !finite(v.Pivot.Y) || !finite(v.Rotation) || v.AlphaMode > BillboardHash || !finite(v.AlphaCutoff) || v.AlphaCutoff < 0 || v.AlphaCutoff > 1 {
			return fmt.Errorf("%w: invalid billboard instance %d", ErrInvalidBillboard, i)
		}
		u0, v0, u1, v1 := v.UVRect[0], v.UVRect[1], v.UVRect[2], v.UVRect[3]
		if !finite(u0) || !finite(v0) || !finite(u1) || !finite(v1) || u0 < 0 || v0 < 0 || u1 > 1 || v1 > 1 || u1 < u0 || v1 < v0 {
			return fmt.Errorf("%w: invalid billboard UV rect %d", ErrInvalidBillboard, i)
		}
	}
	return nil
}

// BillboardInstanceStride is the packed byte size of one billboard instance.
const BillboardInstanceStride = 64

// AppendBillboardData packs billboard instances deterministically for a future GPU vertex buffer.
func AppendBillboardData(dst []byte, values []BillboardInstance) []byte {
	start := len(dst)
	dst = grow(dst, len(values)*BillboardInstanceStride)
	for i, v := range values {
		r := dst[start+i*BillboardInstanceStride:]
		put := func(off int, x float32) { binary.LittleEndian.PutUint32(r[off:], math.Float32bits(x)) }
		put(0, v.Center.X)
		put(4, v.Center.Y)
		put(8, v.Center.Z)
		put(12, v.Size.X)
		put(16, v.Size.Y)
		put(20, v.Pivot.X)
		put(24, v.Pivot.Y)
		put(28, v.Rotation)
		for j, x := range v.UVRect {
			put(32+j*4, x)
		}
		c := uint32(v.Color)
		r[48] = byte(c >> 24)
		r[49] = byte(c >> 16)
		r[50] = byte(c >> 8)
		r[51] = byte(c)
		r[52] = byte(v.AlphaMode)
		if v.Shaded {
			r[53] = 1
		}
		if v.DepthTest {
			r[54] = 1
		}
		if v.DoubleSided {
			r[55] = 1
		}
		if v.FixedSize {
			r[56] = 1
		}
		put(60, v.AlphaCutoff)
	}
	return dst
}
