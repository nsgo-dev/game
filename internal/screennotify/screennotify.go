package screennotify

import (
	"github.com/nsgo-dev/game/pkg/math2d"
	"github.com/nsgo-dev/game/pkg/tilemap"
	"github.com/nsgo-dev/nsgo/core"
)

// Step tests rectBounds against views with hysteresis margin around *onScreen,
// updates *onScreen, invokes onEnter or onExit when the state changes, and
// returns the resulting on-screen state.
func Step(rectBounds core.Bounds, margin float32, onScreen *bool, onEnter, onExit func(), views []*tilemap.Camera) bool {
	rect := math2d.FromBounds(rectBounds)
	if margin < 0 {
		margin = 0
	}
	vis := false
	cameras := 0
	for _, cam := range views {
		if cam == nil {
			continue
		}
		cameras++
		bounds := math2d.FromBounds(cam.VisibleBounds())
		if *onScreen {
			bounds = bounds.Expand(margin)
		}
		if rect.Overlaps(bounds) {
			vis = true
			break
		}
	}
	if cameras == 0 {
		// No view to test against, so everything is on screen (except an empty rectangle).
		vis = !rect.Empty()
	}
	if vis && !*onScreen {
		*onScreen = true
		if onEnter != nil {
			onEnter()
		}
	}
	if !vis && *onScreen {
		*onScreen = false
		if onExit != nil {
			onExit()
		}
	}
	return *onScreen
}
