package text

import "math"

// GenerateSDF converts a binary alpha mask into a deterministic single-channel
// signed-distance field. Distances are encoded into [0,255], with 128 at the
// contour and range pixels spanning the requested distance range.
func GenerateSDF(alpha []uint8, width, height, distanceRange int) []uint8 {
	if width <= 0 || height <= 0 || len(alpha) < width*height {
		return nil
	}
	if distanceRange <= 0 {
		distanceRange = 4
	}
	out := make([]uint8, width*height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			inside := alpha[y*width+x] >= 128
			best := float64(distanceRange)
			for yy := maxInt(0, y-distanceRange); yy < minInt(height, y+distanceRange+1); yy++ {
				for xx := maxInt(0, x-distanceRange); xx < minInt(width, x+distanceRange+1); xx++ {
					if (alpha[yy*width+xx] >= 128) != inside {
						d := math.Hypot(float64(xx-x), float64(yy-y))
						if d < best {
							best = d
						}
					}
				}
			}
			var v int
			if inside {
				v = 128 + int((best/float64(distanceRange))*127)
			} else {
				v = 128 - int((best/float64(distanceRange))*127)
			}
			if v < 0 {
				v = 0
			}
			if v > 255 {
				v = 255
			}
			out[y*width+x] = uint8(v)
		}
	}
	return out
}
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
