// Package flashcolor implements WCAG 2.3.1 / XAG 118 saturated-red flash
// desaturation shared by full-screen flashes, sprite flashes, and particle
// emitters.
package flashcolor

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

// DesaturateRed returns c, or the gray of c's relative luminance when c is a
// saturated red (R/(R+G+B) >= 0.8), preserving its alpha byte.
func DesaturateRed(c core.Color) core.Color {
	r8 := uint32(c >> 24 & 0xff)
	g8 := uint32(c >> 16 & 0xff)
	b8 := uint32(c >> 8 & 0xff)
	// R/(R+G+B) >= 0.8 is equivalent to R >= 4*(G+B) for non-zero R.
	if r8 == 0 || r8 < 4*(g8+b8) {
		return c
	}
	y := 0.2126*srgbToLinear(float64(r8)/255) + 0.7152*srgbToLinear(float64(g8)/255) + 0.0722*srgbToLinear(float64(b8)/255)
	var s float64
	if y <= 0.0031308 {
		s = y * 12.92
	} else {
		s = 1.055*math.Pow(y, 1/2.4) - 0.055
	}
	v := uint32(math.Round(s * 255))
	return core.Color(v<<24|v<<16|v<<8) | (c & 0xff)
}

func srgbToLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}
