//go:build release

package mcp

import (
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/tilemap"
	"github.com/nsgo-dev/nsgo/automation"
)

type cameraOverrideState struct{}

func (b *Bridge) cameraOverrideTools() []automation.Tool { return nil }

func (b *Bridge) clearCameraOverride() {}

// CameraOverrideActive reports whether a detached debug camera override is enabled.
// Release builds compile camera overrides out and always report false.
func (b *Bridge) CameraOverrideActive() bool { return false }

// Camera returns the game's 2D camera unchanged in release builds.
func (b *Bridge) Camera() *tilemap.Camera {
	if b == nil {
		return nil
	}
	return b.gameCamera2D()
}

// Camera3D returns the game's 3D camera unchanged in release builds.
func (b *Bridge) Camera3D() *scene3d.Camera {
	if b == nil {
		return nil
	}
	return b.gameCamera3D()
}

// WithDrawCamera calls fn directly in release builds.
func (b *Bridge) WithDrawCamera(fn func()) {
	if fn != nil {
		fn()
	}
}
