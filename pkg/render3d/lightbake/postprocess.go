package lightbake

import (
	"image"
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
)

// denoiseATrous applies an edge-stopping à-trous wavelet filter guided by chart ID, world normal,
// and world position so corners and separate charts never bleed while Monte Carlo noise is smoothed.
func denoiseATrous(src []math3d.Vec3, gb []texelSample, w, h, iterations int) []math3d.Vec3 {
	if iterations <= 0 || w <= 0 || h <= 0 {
		return src
	}
	kernel := [5]float32{1.0 / 16.0, 1.0 / 4.0, 3.0 / 8.0, 1.0 / 4.0, 1.0 / 16.0}
	cur := make([]math3d.Vec3, len(src))
	copy(cur, src)
	next := make([]math3d.Vec3, len(src))

	const (
		sigmaColorSq float32 = 0.65
		sigmaPosSq   float32 = 0.50
		normalPower  float64 = 16.0
	)

	for iter := range iterations {
		step := 1 << iter
		for y := range h {
			for x := range w {
				idx := y*w + x
				center := &gb[idx]
				if center.priority == 0 {
					next[idx] = cur[idx]
					continue
				}
				cCol := cur[idx]
				var sum math3d.Vec3
				var wSum float32
				for ky := -2; ky <= 2; ky++ {
					ny := y + ky*step
					if ny < 0 || ny >= h {
						continue
					}
					wkY := kernel[ky+2]
					for kx := -2; kx <= 2; kx++ {
						nx := x + kx*step
						if nx < 0 || nx >= w {
							continue
						}
						nIdx := ny*w + nx
						nbr := &gb[nIdx]
						if nbr.priority == 0 || nbr.chartID != center.chartID {
							continue
						}
						wK := wkY * kernel[kx+2]
						ndot := max(center.normal.Dot(nbr.normal), 0)
						wN := float32(math.Pow(float64(ndot), normalPower))
						dp := center.worldPos.Sub(nbr.worldPos)
						wP := float32(math.Exp(-float64(dp.LenSq()) / float64(2*sigmaPosSq*float32(step*step))))
						dc := cCol.Sub(cur[nIdx])
						wC := float32(math.Exp(-float64(dc.LenSq()) / float64(2*sigmaColorSq)))
						weight := wK * wN * wP * wC
						sum = sum.Add(cur[nIdx].Scale(weight))
						wSum += weight
					}
				}
				if wSum > 1e-8 {
					next[idx] = sum.Scale(1 / wSum)
				} else {
					next[idx] = cCol
				}
			}
		}
		cur, next = next, cur
	}
	return cur
}

// denoiseBilateral applies a 5x5 edge-stopping bilateral filter guided by chart ID, world normal,
// and world position.
func denoiseBilateral(src []math3d.Vec3, gb []texelSample, w, h int) []math3d.Vec3 {
	if w <= 0 || h <= 0 {
		return src
	}
	out := make([]math3d.Vec3, len(src))
	const (
		sigmaSpatialSq float32 = 2.0
		sigmaColorSq   float32 = 0.20
		sigmaPosSq     float32 = 0.50
		normalPower    float64 = 16.0
	)
	for y := range h {
		for x := range w {
			idx := y*w + x
			center := &gb[idx]
			if center.priority == 0 {
				out[idx] = src[idx]
				continue
			}
			cCol := src[idx]
			var sum math3d.Vec3
			var wSum float32
			for dy := -2; dy <= 2; dy++ {
				ny := y + dy
				if ny < 0 || ny >= h {
					continue
				}
				for dx := -2; dx <= 2; dx++ {
					nx := x + dx
					if nx < 0 || nx >= w {
						continue
					}
					nIdx := ny*w + nx
					nbr := &gb[nIdx]
					if nbr.priority == 0 || nbr.chartID != center.chartID {
						continue
					}
					d2 := float32(dx*dx + dy*dy)
					wS := float32(math.Exp(-float64(d2) / float64(2*sigmaSpatialSq)))
					ndot := max(center.normal.Dot(nbr.normal), 0)
					wN := float32(math.Pow(float64(ndot), normalPower))
					dp := center.worldPos.Sub(nbr.worldPos)
					wP := float32(math.Exp(-float64(dp.LenSq()) / float64(2*sigmaPosSq)))
					dc := cCol.Sub(src[nIdx])
					wC := float32(math.Exp(-float64(dc.LenSq()) / float64(2*sigmaColorSq)))
					weight := wS * wN * wP * wC
					sum = sum.Add(src[nIdx].Scale(weight))
					wSum += weight
				}
			}
			if wSum > 1e-8 {
				out[idx] = sum.Scale(1 / wSum)
			} else {
				out[idx] = cCol
			}
		}
	}
	return out
}

// dilateAtlas expands valid texel values outward into empty gutter texels over passes iterations
// (8-connected neighborhood average) so bilinear texture filtering never reads black gutter pixels.
func dilateAtlas(irr []math3d.Vec3, dirBuf []math3d.Vec3, dirCoh []float32, valid []bool, w, h, passes int) {
	if passes <= 0 || w <= 0 || h <= 0 {
		return
	}
	hasDir := len(dirBuf) == len(irr) && len(dirCoh) == len(irr)
	curValid := make([]bool, len(valid))
	copy(curValid, valid)
	nextValid := make([]bool, len(valid))
	nextIrr := make([]math3d.Vec3, len(irr))
	var nextDir []math3d.Vec3
	var nextCoh []float32
	if hasDir {
		nextDir = make([]math3d.Vec3, len(dirBuf))
		nextCoh = make([]float32, len(dirCoh))
	}

	for range passes {
		copy(nextValid, curValid)
		copy(nextIrr, irr)
		if hasDir {
			copy(nextDir, dirBuf)
			copy(nextCoh, dirCoh)
		}
		changed := false
		for y := range h {
			for x := range w {
				idx := y*w + x
				if curValid[idx] {
					continue
				}
				var sumIrr, sumDir math3d.Vec3
				var sumCoh float32
				count := 0
				for dy := -1; dy <= 1; dy++ {
					ny := y + dy
					if ny < 0 || ny >= h {
						continue
					}
					for dx := -1; dx <= 1; dx++ {
						if dx == 0 && dy == 0 {
							continue
						}
						nx := x + dx
						if nx < 0 || nx >= w {
							continue
						}
						nIdx := ny*w + nx
						if !curValid[nIdx] {
							continue
						}
						sumIrr = sumIrr.Add(irr[nIdx])
						if hasDir {
							sumDir = sumDir.Add(dirBuf[nIdx])
							sumCoh += dirCoh[nIdx]
						}
						count++
					}
				}
				if count > 0 {
					inv := 1 / float32(count)
					nextIrr[idx] = sumIrr.Scale(inv)
					if hasDir {
						d := sumDir.Scale(inv)
						if dl := d.Len(); dl > 1e-8 {
							d = d.Scale(1 / dl)
						}
						nextDir[idx] = d
						nextCoh[idx] = sumCoh * inv
					}
					nextValid[idx] = true
					changed = true
				}
			}
		}
		copy(irr, nextIrr)
		if hasDir {
			copy(dirBuf, nextDir)
			copy(dirCoh, nextCoh)
		}
		curValid, nextValid = nextValid, curValid
		if !changed {
			break
		}
	}
}

// encodeDirectionalImage packs L1 SH dominant direction (XYZ in [-1, 1] -> RGB [0, 255]) and
// directionality coherence ([0, 1] -> A [0, 255]) into a straight-alpha *image.NRGBA.
func encodeDirectionalImage(dir []math3d.Vec3, coh []float32, w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	toByte := func(v float32) uint8 {
		v = math3d.Clamp(v, 0, 1)
		return uint8(math.Round(float64(v) * 255))
	}
	for y := range h {
		for x := range w {
			idx := y*w + x
			d := dir[idx]
			if l := d.Len(); l > 1e-8 {
				d = d.Scale(1 / l)
			} else {
				d = math3d.Vec3{Y: 1}
			}
			off := img.PixOffset(x, y)
			img.Pix[off+0] = toByte(d.X*0.5 + 0.5)
			img.Pix[off+1] = toByte(d.Y*0.5 + 0.5)
			img.Pix[off+2] = toByte(d.Z*0.5 + 0.5)
			img.Pix[off+3] = toByte(coh[idx])
		}
	}
	return img
}
