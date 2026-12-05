package scene3d_test

import (
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
)

func TestFlyControllerLookAtAndMaxLookDelta(t *testing.T) {
	pos := math3d.Vec3{X: 5, Y: 30, Z: 420}
	target := math3d.Vec3{X: -2, Y: 23, Z: 350}
	ctrl := scene3d.NewFlyController(pos, target)

	wantDir := target.Sub(pos).Norm()
	gotDir := ctrl.Forward()
	if dot := wantDir.Dot(gotDir); dot < 0.9999 {
		t.Fatalf("Forward() = %v, want direction %v (dot=%v)", gotDir, wantDir, dot)
	}

	// Normal look delta applies cleanly.
	yawBefore, pitchBefore := ctrl.Yaw, ctrl.Pitch
	ctrl.Look(0.1, -0.05)
	if math.Abs(float64(ctrl.Yaw-(yawBefore+0.1))) > 1e-5 || math.Abs(float64(ctrl.Pitch-(pitchBefore-0.05))) > 1e-5 {
		t.Fatalf("normal Look did not apply: got (%v, %v)", ctrl.Yaw, ctrl.Pitch)
	}

	// Oversized spike exceeding MaxLookDelta is dropped.
	yawBefore, pitchBefore = ctrl.Yaw, ctrl.Pitch
	ctrl.Look(2.5, 0)
	ctrl.Look(0, -1.8)
	if ctrl.Yaw != yawBefore || ctrl.Pitch != pitchBefore {
		t.Fatalf("spike Look was not ignored: got (%v, %v), want (%v, %v)", ctrl.Yaw, ctrl.Pitch, yawBefore, pitchBefore)
	}
}
