package gametest

import (
	"image"
	"image/color"
	"testing"
)

func solid(c color.RGBA) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 20, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 20; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}
func strobe(n, halfPeriod int, dark, light color.RGBA) []image.Image {
	frames := make([]image.Image, n)
	for i := range frames {
		if i/halfPeriod%2 == 0 {
			frames[i] = solid(dark)
		} else {
			frames[i] = solid(light)
		}
	}
	return frames
}

func TestAnalyzePhotosensitivityFlashes(t *testing.T) {
	black, white := color.RGBA{0, 0, 0, 255}, color.RGBA{255, 255, 255, 255}
	// halfPeriod is the frames each state lasts at 60 Hz; one flash is a dark-light-dark cycle.
	for _, tc := range []struct {
		name       string
		halfPeriod int
		unsafe     bool
	}{
		{"2 Hz", 15, false},
		{"3 Hz", 10, false},
		{"5 Hz", 6, true},
		{"7.5 Hz", 4, true},
	} {
		r := AnalyzePhotosensitivity(strobe(120, tc.halfPeriod, black, white), PhotosensitivityOptions{FrameRate: 60})
		if (len(r.Failures) > 0) != tc.unsafe {
			t.Fatalf("%s strobe failures=%+v", tc.name, r.Failures)
		}
		if tc.unsafe && r.Failures[0].Kind != "flash" {
			t.Fatalf("%s strobe failure kind = %q", tc.name, r.Failures[0].Kind)
		}
	}
}

func TestAnalyzePhotosensitivityIgnoresBrightFlicker(t *testing.T) {
	// Both states are above 0.8 relative luminance, so the change is not a flash however fast it is.
	r := AnalyzePhotosensitivity(strobe(120, 2, color.RGBA{240, 240, 240, 255}, color.RGBA{255, 255, 255, 255}), PhotosensitivityOptions{})
	if len(r.Failures) != 0 {
		t.Fatalf("bright flicker failures=%+v", r.Failures)
	}
}

func TestAnalyzePhotosensitivityCountsARampAsOneChange(t *testing.T) {
	// A fade from black to white over 10 frames and back, twice a second, is two flashes a second.
	frames := make([]image.Image, 120)
	for i := range frames {
		step := i % 30
		if step > 15 {
			step = 30 - step
		}
		v := uint8(min(255, step*255/10))
		frames[i] = solid(color.RGBA{v, v, v, 255})
	}
	if r := AnalyzePhotosensitivity(frames, PhotosensitivityOptions{}); len(r.Failures) != 0 {
		t.Fatalf("ramp failures=%+v", r.Failures)
	}
}

func TestAnalyzePhotosensitivityReportsPatternsAfterAFlash(t *testing.T) {
	frames := strobe(60, 4, color.RGBA{0, 0, 0, 255}, color.RGBA{255, 255, 255, 255})
	img := image.NewRGBA(image.Rect(0, 0, 20, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 20; x++ {
			if x%2 == 1 {
				img.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
			}
		}
	}
	frames = append(frames, img)
	r := AnalyzePhotosensitivity(frames, PhotosensitivityOptions{})
	if len(r.Failures) != 2 || r.Failures[0].Kind != "flash" || r.Failures[1].Kind != "pattern" || r.Failures[1].FirstFrame != 60 {
		t.Fatalf("report=%+v", r)
	}
}

func TestAnalyzePhotosensitivityStripePattern(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 20, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 20; x++ {
			if x%2 == 0 {
				img.SetRGBA(x, y, color.RGBA{0, 0, 0, 255})
			} else {
				img.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
			}
		}
	}
	r := AnalyzePhotosensitivity([]image.Image{img}, PhotosensitivityOptions{})
	if len(r.Failures) != 1 || r.Failures[0].Kind != "pattern" {
		t.Fatalf("report=%+v", r)
	}
}
