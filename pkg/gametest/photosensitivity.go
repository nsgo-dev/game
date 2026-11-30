package gametest

import (
	"fmt"
	"image"
	"math"
)

// PhotosensitivityOptions controls frame analysis. FrameRate defaults to 60 when zero.
type PhotosensitivityOptions struct{ FrameRate float64 }

// PhotosensitivityFailure describes a detected flash or high-contrast pattern.
type PhotosensitivityFailure struct {
	// Kind is "flash" for more than three flashes in one second, or "pattern" for a high-contrast stripe pattern.
	Kind string
	// FirstFrame is the index of the first frame of the failing range.
	FirstFrame int
	// LastFrame is the index of the last frame of the failing range.
	LastFrame int
	// Summary describes the failure for a test log.
	Summary string
}

// PhotosensitivityReport contains failures found in a sequence of rendered frames.
type PhotosensitivityReport struct {
	// Failures lists the flash failure, if any, and every frame with a stripe pattern.
	Failures []PhotosensitivityFailure
}

// AnalyzePhotosensitivity checks rendered frames for repeated full-frame flashes and high-contrast stripe patterns.
//
// A flash is a pair of opposing changes in the frame's mean relative luminance of at least 0.1, where the darker state is below 0.8; more than three flashes within one second of frames fail, and only the first failing second is reported. A frame whose horizontally adjacent pixels differ in relative luminance by at least 0.5 across 20% of the frame fails as a pattern.
func AnalyzePhotosensitivity(frames []image.Image, opts PhotosensitivityOptions) PhotosensitivityReport {
	fps := opts.FrameRate
	if fps <= 0 {
		fps = 60
	}
	window := max(1, int(math.Round(fps)))
	var report PhotosensitivityReport
	if len(frames) == 0 {
		return report
	}
	var transitions []int // frame index of each opposing luminance change
	ext, dir, started, flashed := 0.0, 0, false, false
	for i, frame := range frames {
		if lum, ok := frameStats(frame); ok {
			switch {
			case !started:
				ext, started = lum, true
			case dir != 0 && (lum-ext)*float64(dir) > 0:
				// Still moving the way the last change went: one change, not many.
				ext = lum
			case math.Abs(lum-ext) >= 0.1 && math.Min(lum, ext) < 0.8:
				transitions = append(transitions, i)
				dir = 1
				if lum < ext {
					dir = -1
				}
				ext = lum
			}
		}
		if !flashed && len(transitions) > 0 && transitions[len(transitions)-1] == i {
			first := len(transitions) - 1
			for first > 0 && transitions[first-1] > i-window {
				first--
			}
			if flashes := (len(transitions) - first) / 2; flashes > 3 {
				flashed = true
				report.Failures = append(report.Failures, PhotosensitivityFailure{Kind: "flash", FirstFrame: transitions[first] - 1, LastFrame: i, Summary: fmt.Sprintf("%d full-frame flashes in one second", flashes)})
			}
		}
		if stripes(frame) {
			report.Failures = append(report.Failures, PhotosensitivityFailure{Kind: "pattern", FirstFrame: i, LastFrame: i, Summary: "high-contrast stripe pattern covers at least 20% of the frame"})
		}
	}
	return report
}

func frameStats(img image.Image) (float64, bool) {
	if img == nil {
		return 0, false
	}
	b := img.Bounds()
	if b.Empty() {
		return 0, false
	}
	var sum float64
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			sum += luminance(float64(r)/65535, float64(g)/65535, float64(bl)/65535)
		}
	}
	return sum / float64(b.Dx()*b.Dy()), true
}

// luminance returns the relative luminance of an sRGB color whose channels are in [0, 1].
func luminance(r, g, b float64) float64 {
	return 0.2126*linear(r) + 0.7152*linear(g) + 0.0722*linear(b)
}

func linear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func stripes(img image.Image) bool {
	if img == nil {
		return false
	}
	b := img.Bounds()
	if b.Dx() < 4 || b.Dy() < 4 {
		return false
	}
	var edges int
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X + 1; x < b.Max.X; x++ {
			a := img.At(x-1, y)
			c := img.At(x, y)
			ar, ag, ab, _ := a.RGBA()
			cr, cg, cb, _ := c.RGBA()
			if math.Abs(luminance(float64(ar)/65535, float64(ag)/65535, float64(ab)/65535)-luminance(float64(cr)/65535, float64(cg)/65535, float64(cb)/65535)) >= 0.5 {
				edges++
			}
		}
	}
	return float64(edges)/float64((b.Dx()-1)*b.Dy()) >= 0.2
}
