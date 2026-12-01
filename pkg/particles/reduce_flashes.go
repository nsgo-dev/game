package particles

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// ReducedFlashAlpha caps particle opacity when Emitter.ReduceFlashes or
// Emitter3D.ReduceFlashes reports true, turning harsh strobe particles into a
// low-contrast tint.
const ReducedFlashAlpha float32 = 0.25

// MaxReducedBurstsPerSecond is the most bursts an emitter allows in any rolling
// simulated second while ReduceFlashes reports true, keeping strobe-like
// repeating bursts within the WCAG 2.3.1 / XAG 118 three-flashes-per-second
// guideline.
const MaxReducedBurstsPerSecond = 3

// allowReducedBurst checks whether a burst at simulated time now fits within
// the rolling closed one-second window of MaxReducedBurstsPerSecond bursts,
// recording it when allowed.
func allowReducedBurst(times *[]time.Duration, now time.Duration) bool {
	ts := *times
	cut := now - time.Second
	first := 0
	for first < len(ts) && ts[first] < cut {
		first++
	}
	ts = append(ts[:0], ts[first:]...)
	if len(ts) >= MaxReducedBurstsPerSecond {
		*times = ts
		return false
	}
	*times = append(ts, now)
	return true
}

// desaturateRedColor returns c, or the gray of c's relative luminance when c is
// a saturated red (R/(R+G+B) >= 0.8), preserving its alpha byte.
func desaturateRedColor(c core.Color) core.Color {
	r, g, b, _ := c.Components()
	if sum := r + g + b; sum == 0 || r/sum < 0.8 {
		return c
	}
	y := 0.2126*srgbToLinear(r) + 0.7152*srgbToLinear(g) + 0.0722*srgbToLinear(b)
	v := uint32(math.Round(linearToSRGB(y) * 255))
	return core.Color(v<<24|v<<16|v<<8) | (c & 0xff)
}

func srgbToLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func linearToSRGB(v float64) float64 {
	if v <= 0.0031308 {
		return v * 12.92
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}
