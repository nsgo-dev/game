package physics

import "github.com/nsgo-dev/nsgo/core"

// RaycastShape tests the segment from from to to against a standalone shape.
// It returns the first intersection in the segment. The helper is equivalent to
// a World raycast with one body and keeps callers that store shapes outside a
// physics world allocation-free.
func RaycastShape(from, to core.Point, shape Shape) (RaycastHit, bool) {
	if shape.Empty() {
		return RaycastHit{}, false
	}
	fx, fy := float64(from.X), float64(from.Y)
	h, ok := raycastShape(fx, fy, float64(to.X)-fx, float64(to.Y)-fy, shape)
	return h, ok
}
