package sceneformat

import (
	"fmt"
	"math"
	"time"
)

// EightDirectionConfig configures deterministic top-down movement for an eight_direction scene component.
type EightDirectionConfig struct {
	MaxSpeed     float32
	Acceleration float32
	Deceleration float32
	Directions   int
}

// Validate checks the numeric limits shared by the eight_direction component schema and runtime stepper.
func (c EightDirectionConfig) Validate() error {
	if !finiteFloat32(c.MaxSpeed) || !finiteFloat32(c.Acceleration) || !finiteFloat32(c.Deceleration) || c.MaxSpeed < 0 || c.Acceleration < 0 || c.Deceleration < 0 {
		return fmt.Errorf("sceneformat: eight_direction movement settings must be finite and non-negative")
	}
	if c.Directions != 4 && c.Directions != 8 {
		return fmt.Errorf("sceneformat: eight_direction directions must be 4 or 8")
	}
	return nil
}

// EightDirectionState is the persistent velocity state of one eight_direction mover.
type EightDirectionState struct {
	VelocityX float32
	VelocityY float32
}

// EightDirectionResult is the resolved velocity and direction for a fixed step.
type EightDirectionResult struct {
	VelocityX  float32
	VelocityY  float32
	DirectionX float32
	DirectionY float32
	Moving     bool
	Angle      float32
}

// StepEightDirection advances one mover using an input axis in [-1, 1]. Input is normalized and quantized to four or eight directions; the velocity then moves in a straight line toward the quantized direction at MaxSpeed by at most Acceleration*dt, or toward rest by at most Deceleration*dt when the input is released, so replaying the same inputs with the same fixed step duration gives the same velocities.
func StepEightDirection(state *EightDirectionState, axisX, axisY float32, dt time.Duration, cfg EightDirectionConfig) (EightDirectionResult, error) {
	if state == nil {
		return EightDirectionResult{}, fmt.Errorf("sceneformat: nil eight_direction state")
	}
	if err := cfg.Validate(); err != nil {
		return EightDirectionResult{}, err
	}
	if !finiteFloat32(axisX) || !finiteFloat32(axisY) {
		return EightDirectionResult{}, fmt.Errorf("sceneformat: eight_direction input must be finite")
	}
	if dt <= 0 {
		return EightDirectionResult{VelocityX: state.VelocityX, VelocityY: state.VelocityY, Moving: state.VelocityX != 0 || state.VelocityY != 0}, nil
	}
	dx, dy := quantizeEightDirection(axisX, axisY, cfg.Directions)
	targetX, targetY := dx*cfg.MaxSpeed, dy*cfg.MaxSpeed
	seconds := float64(dt) / float64(time.Second)
	rate := cfg.Acceleration
	if dx == 0 && dy == 0 {
		rate = cfg.Deceleration
	}
	state.VelocityX, state.VelocityY = approachVector(state.VelocityX, state.VelocityY, targetX, targetY, float64(rate)*seconds)
	moving := state.VelocityX != 0 || state.VelocityY != 0
	angle := float32(0)
	if moving {
		angle = float32(math.Atan2(float64(state.VelocityY), float64(state.VelocityX)) * 180 / math.Pi)
	}
	return EightDirectionResult{VelocityX: state.VelocityX, VelocityY: state.VelocityY, DirectionX: dx, DirectionY: dy, Moving: moving, Angle: angle}, nil
}

func quantizeEightDirection(x, y float32, directions int) (float32, float32) {
	if x == 0 && y == 0 {
		return 0, 0
	}
	angle := math.Atan2(float64(y), float64(x))
	steps := directions
	sector := math.Round(angle / (2 * math.Pi / float64(steps)))
	quantized := sector * (2 * math.Pi / float64(steps))
	qx, qy := float32(math.Cos(quantized)), float32(math.Sin(quantized))
	if math.Abs(float64(qx)) < 1e-6 {
		qx = 0
	}
	if math.Abs(float64(qy)) < 1e-6 {
		qy = 0
	}
	return qx, qy
}

// approachVector moves (x, y) toward (tx, ty) by at most delta along the straight line between them, so a diagonal accelerates and stops at the configured rate rather than that rate on each axis.
func approachVector(x, y, tx, ty float32, delta float64) (float32, float32) {
	if delta <= 0 {
		return x, y
	}
	ex, ey := float64(tx-x), float64(ty-y)
	dist := math.Hypot(ex, ey)
	if dist <= delta {
		return tx, ty
	}
	k := delta / dist
	return x + float32(ex*k), y + float32(ey*k)
}

func finiteFloat32(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }
