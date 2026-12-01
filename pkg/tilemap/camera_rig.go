package tilemap

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// CameraRig drives a Camera to follow a target with an offset, view-fraction drag margins (dead zone), velocity look-ahead, separate position/rotation/zoom smoothing, and smoothed bounds transitions.
//
// Leave Camera.Follow for simple exponential chasing; use CameraRig when a 2D camera needs dead zones, look-ahead, smoothed limits, or rotation and zoom smoothing. Zero fields disable their feature or snap immediately, and Step performs zero heap allocations.
type CameraRig struct {
	// Camera is the camera this rig moves. Step and Snap are no-ops when Camera is nil.
	Camera *Camera
	// Offset shifts the view center relative to the target in world points.
	Offset core.Point
	// DeadZone defines the drag-margin dead zone as fractions of the view size, centered on Origin (in view-size fractions; zero Origin centers the dead zone on the view). Size width and height are clamped to [0, 1]; zero disables the dead zone. Use DragMargins to build asymmetric left/right/top/bottom margins.
	DeadZone core.Bounds
	// LookAhead scales target velocity into world-point lead ahead of the target, capped by MaxLookAhead.
	LookAhead core.Point
	// MaxLookAhead caps the Euclidean length of the look-ahead vector in world points; 0 leaves it uncapped and negative disables look-ahead.
	MaxLookAhead float32
	// PositionSpeed is the exponential smoothing rate per second for position and look-ahead; <= 0 snaps immediately.
	PositionSpeed float32
	// RotationSpeed is the exponential smoothing rate per second for rotation when FollowRotation is true; <= 0 snaps immediately.
	RotationSpeed float32
	// ZoomSpeed is the exponential smoothing rate per second for zoom changes set via SetZoom; <= 0 snaps immediately.
	ZoomSpeed float32
	// LimitSpeed is the exponential smoothing rate per second for easing into changed Camera.Bounds; <= 0 hard-clamps immediately.
	LimitSpeed float32
	// FollowRotation rotates the camera toward targetRot along the shortest arc when true; false ignores targetRot.
	FollowRotation bool

	initialized   bool
	anchorX       float64
	anchorY       float64
	lookAheadX    float64
	lookAheadY    float64
	targetZoom    float32
	hasTargetZoom bool
	hasEffBounds  bool
	effMinX       float64
	effMinY       float64
	effMaxX       float64
	effMaxY       float64
}

// DragMargins returns a DeadZone bounds value for asymmetric drag margins given as fractions of the view size from the view center in each direction (left, right, top, bottom). Non-finite or negative values clamp to 0; if opposite margins sum above 1 they are scaled down proportionally so their sum is 1.
func DragMargins(left, right, top, bottom float32) core.Bounds {
	l := clampMargin(left)
	r := clampMargin(right)
	if sum := l + r; sum > 1 {
		l /= sum
		r /= sum
	}
	t := clampMargin(top)
	b := clampMargin(bottom)
	if sum := t + b; sum > 1 {
		t /= sum
		b /= sum
	}
	return core.Bounds{
		Origin: core.Point{
			X: core.Points((r - l) / 2),
			Y: core.Points((b - t) / 2),
		},
		Size: core.Size{
			Width:  core.Points(l + r),
			Height: core.Points(t + b),
		},
	}
}

func clampMargin(v float32) float64 {
	if !isFinite32(v) || v <= 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return float64(v)
}

// SetZoom sets the target zoom factor that Step eases Camera.Zoom toward at ZoomSpeed (or snaps to when ZoomSpeed <= 0). Non-positive or non-finite values are ignored.
func (r *CameraRig) SetZoom(z float32) {
	if r == nil || !isFinite32(z) || z <= 0 {
		return
	}
	r.targetZoom = z
	r.hasTargetZoom = true
}

// Snap immediately moves the camera to target (plus Offset), clears any accumulated look-ahead, applies any pending SetZoom and targetRot (when FollowRotation is true), snaps smoothed limits to the current Camera.Bounds, clamps to Bounds, and calls Camera.ResetInterpolation. Use it on spawns, teleports, or camera cuts.
func (r *CameraRig) Snap(target core.Point, targetRot float32) {
	if r == nil || r.Camera == nil {
		return
	}
	c := r.Camera
	if r.hasTargetZoom {
		c.Zoom = r.targetZoom
	}
	if r.FollowRotation && isFinite32(targetRot) {
		c.Rotation = float32(math.Remainder(float64(targetRot), 2*math.Pi))
	}
	r.lookAheadX, r.lookAheadY = 0, 0

	if isFinite32(float32(target.X)) && isFinite32(float32(target.Y)) {
		ox, oy := finiteOrZero(float32(r.Offset.X)), finiteOrZero(float32(r.Offset.Y))
		r.anchorX = float64(target.X) + ox
		r.anchorY = float64(target.Y) + oy
		c.X = float32(r.anchorX)
		c.Y = float32(r.anchorY)
	} else if !r.initialized {
		r.anchorX, r.anchorY = finiteOrZero(c.X), finiteOrZero(c.Y)
	}
	if c.Bounds != nil && finiteBounds(*c.Bounds) {
		b := *c.Bounds
		r.effMinX = float64(b.Origin.X)
		r.effMinY = float64(b.Origin.Y)
		r.effMaxX = r.effMinX + float64(b.Size.Width)
		r.effMaxY = r.effMinY + float64(b.Size.Height)
		r.hasEffBounds = true
		c.Clamp()
	} else {
		r.hasEffBounds = false
	}
	r.initialized = true
	c.ResetInterpolation()
}

// Step advances the camera rig over fixed step dt toward target with velocity targetVel and rotation targetRot (in radians).
//
// Step is frame-rate independent, deterministic, zero-allocation, and safe on dt <= 0, huge dt, or non-finite inputs.
func (r *CameraRig) Step(target core.Point, targetVel core.Point, targetRot float32, dt time.Duration) {
	if r == nil || r.Camera == nil || dt <= 0 {
		return
	}
	dtSec := dt.Seconds()
	if !isFinite64(dtSec) || dtSec <= 0 {
		return
	}
	c := r.Camera
	wasInitialized := r.initialized

	// 1. Zoom smoothing (before dead zone and bounds so extents use the updated zoom).
	if r.hasTargetZoom {
		curZ := c.zoom()
		tz := float64(r.targetZoom)
		za := expAlpha(r.ZoomSpeed, dtSec)
		nextZ := curZ + (tz-curZ)*za
		if isFinite64(nextZ) && nextZ > 0 {
			c.Zoom = float32(nextZ)
		}
	}

	// 2. Rotation smoothing along the shortest arc across ±π.
	if r.FollowRotation && isFinite32(targetRot) {
		curRot := finiteOrZero(c.Rotation)
		diff := math.Remainder(float64(targetRot)-curRot, 2*math.Pi)
		ra := expAlpha(r.RotationSpeed, dtSec)
		c.Rotation = float32(math.Remainder(curRot+diff*ra, 2*math.Pi))
	}

	// 3. Look-ahead from target velocity, capped by MaxLookAhead and smoothed with PositionSpeed.
	var rawLAX, rawLAY float64
	if !(r.MaxLookAhead < 0) &&
		isFinite32(float32(targetVel.X)) && isFinite32(float32(targetVel.Y)) &&
		isFinite32(float32(r.LookAhead.X)) && isFinite32(float32(r.LookAhead.Y)) {
		rawLAX = float64(targetVel.X) * float64(r.LookAhead.X)
		rawLAY = float64(targetVel.Y) * float64(r.LookAhead.Y)
		if r.MaxLookAhead > 0 && isFinite32(r.MaxLookAhead) {
			if mag := math.Hypot(rawLAX, rawLAY); mag > float64(r.MaxLookAhead) {
				scale := float64(r.MaxLookAhead) / mag
				rawLAX *= scale
				rawLAY *= scale
			}
		}
	}
	pa := expAlpha(r.PositionSpeed, dtSec)
	r.lookAheadX += (rawLAX - r.lookAheadX) * pa
	r.lookAheadY += (rawLAY - r.lookAheadY) * pa

	// 4. Dead zone (drag margins) + Offset + position smoothing.
	nextX, nextY := finiteOrZero(c.X), finiteOrZero(c.Y)
	if !wasInitialized {
		r.anchorX, r.anchorY = nextX, nextY
	}
	if isFinite32(float32(target.X)) && isFinite32(float32(target.Y)) {
		ox, oy := finiteOrZero(float32(r.Offset.X)), finiteOrZero(float32(r.Offset.Y))
		aimX := float64(target.X) + ox
		aimY := float64(target.Y) + oy

		z := c.zoom()
		viewW := math.Max(0, finiteOrZero(c.Width)) / z
		viewH := math.Max(0, finiteOrZero(c.Height)) / z
		dzW := clampMargin(float32(r.DeadZone.Size.Width)) * viewW
		dzH := clampMargin(float32(r.DeadZone.Size.Height)) * viewH
		dzOffX := clampUnitSigned(float32(r.DeadZone.Origin.X)) * viewW
		dzOffY := clampUnitSigned(float32(r.DeadZone.Origin.Y)) * viewH

		minLX, maxLX := dzOffX-dzW/2, dzOffX+dzW/2
		minLY, maxLY := dzOffY-dzH/2, dzOffY+dzH/2

		dx := aimX - r.anchorX
		dy := aimY - r.anchorY
		lx, ly := dx, dy
		var sin, cos float64
		rot := finiteOrZero(c.Rotation)
		if rot != 0 {
			sin, cos = math.Sincos(rot)
			lx = dx*cos + dy*sin
			ly = -dx*sin + dy*cos
		}

		var pushX, pushY float64
		if lx < minLX {
			pushX = lx - minLX
		} else if lx > maxLX {
			pushX = lx - maxLX
		}
		if ly < minLY {
			pushY = ly - minLY
		} else if ly > maxLY {
			pushY = ly - maxLY
		}

		if pushX != 0 || pushY != 0 {
			if rot != 0 {
				r.anchorX += pushX*cos - pushY*sin
				r.anchorY += pushX*sin + pushY*cos
			} else {
				r.anchorX += pushX
				r.anchorY += pushY
			}
		}

		desiredX := r.anchorX + r.lookAheadX
		desiredY := r.anchorY + r.lookAheadY
		nextX += (desiredX - nextX) * pa
		nextY += (desiredY - nextY) * pa
	}

	// 5. Smoothed limits (or hard clamp when LimitSpeed <= 0).
	if c.Bounds == nil {
		r.hasEffBounds = false
	} else if finiteBounds(*c.Bounds) {
		b := *c.Bounds
		tMinX := float64(b.Origin.X)
		tMinY := float64(b.Origin.Y)
		tMaxX := tMinX + float64(b.Size.Width)
		tMaxY := tMinY + float64(b.Size.Height)

		if !r.hasEffBounds {
			if !wasInitialized || !isFinite32(r.LimitSpeed) || r.LimitSpeed <= 0 {
				r.effMinX, r.effMinY, r.effMaxX, r.effMaxY = tMinX, tMinY, tMaxX, tMaxY
			} else {
				hw, hh := c.halfExtents()
				curX, curY := finiteOrZero(c.X), finiteOrZero(c.Y)
				r.effMinX = math.Min(tMinX, curX-hw)
				r.effMinY = math.Min(tMinY, curY-hh)
				r.effMaxX = math.Max(tMaxX, curX+hw)
				r.effMaxY = math.Max(tMaxY, curY+hh)
			}
			r.hasEffBounds = true
		}

		la := expAlpha(r.LimitSpeed, dtSec)
		r.effMinX += (tMinX - r.effMinX) * la
		r.effMinY += (tMinY - r.effMinY) * la
		r.effMaxX += (tMaxX - r.effMaxX) * la
		r.effMaxY += (tMaxY - r.effMaxY) * la

		eff := core.Bounds{
			Origin: core.Point{X: core.Points(r.effMinX), Y: core.Points(r.effMinY)},
			Size:   core.Size{Width: core.Points(r.effMaxX - r.effMinX), Height: core.Points(r.effMaxY - r.effMinY)},
		}
		nextX, nextY = c.clampPoint(nextX, nextY, eff)
	}

	c.X = float32(nextX)
	c.Y = float32(nextY)
	r.initialized = true
}

// expAlpha returns the frame-rate-independent exponential smoothing factor 1 - exp(-speed*dtSec).
// speed <= 0 (or +Inf) snaps (returns 1); NaN or -Inf holds (returns 0).
func expAlpha(speed float32, dtSec float64) float64 {
	if dtSec <= 0 {
		return 0
	}
	s := float64(speed)
	if math.IsNaN(s) || math.IsInf(s, -1) {
		return 0
	}
	if s <= 0 || math.IsInf(s, 1) {
		return 1
	}
	arg := -s * dtSec
	if arg < -700 {
		return 1
	}
	return 1 - math.Exp(arg)
}

func clampUnitSigned(v float32) float64 {
	if !isFinite32(v) {
		return 0
	}
	if v < -1 {
		return -1
	}
	if v > 1 {
		return 1
	}
	return float64(v)
}

func finiteOrZero(v float32) float64 {
	if !isFinite32(v) {
		return 0
	}
	return float64(v)
}

func finiteBounds(b core.Bounds) bool {
	return isFinite32(float32(b.Origin.X)) &&
		isFinite32(float32(b.Origin.Y)) &&
		isFinite32(float32(b.Size.Width)) &&
		isFinite32(float32(b.Size.Height))
}
