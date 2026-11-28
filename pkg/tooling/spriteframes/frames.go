// Package spriteframes provides deterministic processing for captured 2D frames.
package spriteframes

import (
	"image"
	"image/color"
	"math"
)

type KeyOptions struct {
	Color               color.NRGBA
	Tolerance, Softness float64
	Despill             bool
}

func ChromaKey(frames []*image.NRGBA, o KeyOptions) []*image.NRGBA {
	out := make([]*image.NRGBA, len(frames))
	tol := o.Tolerance
	if tol <= 0 {
		tol = 24
	}
	soft := o.Softness
	if soft <= 0 {
		soft = 2
	}
	for i, im := range frames {
		n := image.NewNRGBA(im.Bounds())
		for y := im.Rect.Min.Y; y < im.Rect.Max.Y; y++ {
			for x := im.Rect.Min.X; x < im.Rect.Max.X; x++ {
				c := im.NRGBAAt(x, y)
				d := math.Sqrt(float64((int(c.R)-int(o.Color.R))*(int(c.R)-int(o.Color.R)) + (int(c.G)-int(o.Color.G))*(int(c.G)-int(o.Color.G)) + (int(c.B)-int(o.Color.B))*(int(c.B)-int(o.Color.B))))
				a := float64(c.A)
				if d < tol {
					a = 0
				} else if d < tol+soft {
					a *= (d - tol) / soft
				}
				if o.Despill && a > 0 {
					if o.Color.G > o.Color.R && c.G > c.R {
						c.G = c.R
					}
					if o.Color.R > o.Color.B && c.R > c.B {
						c.R = c.B
					}
				}
				c.A = uint8(a)
				n.SetNRGBA(x, y, c)
			}
		}
		out[i] = n
	}
	return out
}

type SeamOptions struct{ MinFrames, MaxFrames int }

func LoopSeam(frames []*image.NRGBA, o SeamOptions) (start, end int, out []*image.NRGBA) {
	if len(frames) < 2 {
		return 0, 0, frames
	}
	min, max := o.MinFrames, o.MaxFrames
	if min < 1 {
		min = 1
	}
	if max <= 0 || max >= len(frames) {
		max = len(frames) - 1
	}
	best := math.Inf(1)
	for i := 0; i < len(frames)-min; i++ {
		for j := i + min; j <= max && j < len(frames); j++ {
			d := frameDiff(frames[i], frames[j])
			if d < best {
				best, start, end = d, i, j
			}
		}
	}
	out = append([]*image.NRGBA(nil), frames[:end]...)
	return
}
func frameDiff(a, b *image.NRGBA) float64 {
	n := 0.
	r := a.Bounds()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			p, q := a.NRGBAAt(x, y), b.NRGBAAt(x, y)
			n += math.Abs(float64(p.R)-float64(q.R)) + math.Abs(float64(p.G)-float64(q.G)) + math.Abs(float64(p.B)-float64(q.B))
		}
	}
	return n
}

type AnchorMode uint8

const (
	AnchorBottomCenter AnchorMode = iota
	AnchorCenter
)

func Anchor(frames []*image.NRGBA, mode AnchorMode) []*image.NRGBA {
	if len(frames) == 0 {
		return nil
	}
	r := frames[0].Bounds()
	for _, im := range frames {
		r = r.Union(im.Bounds())
	}
	out := make([]*image.NRGBA, len(frames))
	for i, im := range frames {
		n := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
		dx, dy := 0, 0
		if mode == AnchorBottomCenter {
			dx = (r.Dx() - im.Bounds().Dx()) / 2
			dy = r.Dy() - im.Bounds().Dy()
		} else {
			dx = (r.Dx() - im.Bounds().Dx()) / 2
			dy = (r.Dy() - im.Bounds().Dy()) / 2
		}
		for y := 0; y < im.Bounds().Dy(); y++ {
			for x := 0; x < im.Bounds().Dx(); x++ {
				n.SetNRGBA(dx+x, dy+y, im.NRGBAAt(im.Bounds().Min.X+x, im.Bounds().Min.Y+y))
			}
		}
		out[i] = n
	}
	return out
}
