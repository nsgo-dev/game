package particles_test

import (
	"math"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/particles"
	"github.com/nsgo-dev/nsgo/core"
)

func TestEmitterReduceFlashesLimitsScheduledStrobeBursts(t *testing.T) {
	reduce := true
	e := &particles.Emitter{
		MaxParticles: 100,
		LifetimeMin:  2 * time.Second,
		LifetimeMax:  2 * time.Second,
		Bursts: []particles.Burst{
			{Time: 0, Count: 4, Cycles: -1, Interval: 100 * time.Millisecond}, // 10 Hz strobe
		},
		ColorCurve:    particles.ColorCurve{{T: 0, Color: core.RGB(0xff0000)}, {T: 1, Color: core.RGB(0xff0000)}},
		ReduceFlashes: func() bool { return reduce },
		Seed:          7,
	}
	// Step 1 second in 50ms increments (10 scheduled firings).
	for range 20 {
		e.Update(50 * time.Millisecond)
	}
	// At most MaxReducedBurstsPerSecond (3) bursts fire in the first second -> 3 * 4 = 12 particles.
	if got := e.Count(); got != 12 {
		t.Fatalf("10 Hz strobe under ReduceFlashes emitted %d particles in 1s, want 12 (3 bursts of 4)", got)
	}
	for i, p := range e.Particles() {
		if p.Alpha > particles.ReducedFlashAlpha+1e-6 {
			t.Fatalf("particle %d alpha = %g, want <= %g", i, p.Alpha, particles.ReducedFlashAlpha)
		}
		r, g, b, _ := p.Color.Components()
		if math.Abs(r-g) > 0.01 || math.Abs(g-b) > 0.01 {
			t.Fatalf("particle %d red color was not desaturated: (%g, %g, %g)", i, r, g, b)
		}
	}
}

func TestEmitterReduceFlashesLimitsManualBurstsAndTogglesOff(t *testing.T) {
	reduce := true
	e := &particles.Emitter{
		MaxParticles:  100,
		LifetimeMin:   5 * time.Second,
		LifetimeMax:   5 * time.Second,
		ReduceFlashes: func() bool { return reduce },
		Seed:          11,
	}
	// 8 manual bursts in 1 second (every 125ms).
	for range 8 {
		e.Burst(5)
		e.Update(125 * time.Millisecond)
	}
	if got := e.Count(); got != 15 {
		t.Fatalf("8 manual bursts/s under ReduceFlashes emitted %d particles, want 15 (3 bursts of 5)", got)
	}
	// After the rolling second passes, another burst succeeds.
	e.Update(125 * time.Millisecond)
	e.Burst(5)
	if got := e.Count(); got != 20 {
		t.Fatalf("burst after rolling second emitted total %d, want 20", got)
	}
	// Turning ReduceFlashes off restores full alpha and burst rate.
	reduce = false
	e.Clear()
	for range 8 {
		e.Burst(5)
		e.Update(125 * time.Millisecond)
	}
	if got := e.Count(); got != 40 {
		t.Fatalf("8 manual bursts/s with ReduceFlashes off emitted %d particles, want 40", got)
	}
	if p := e.Particles()[0]; p.Alpha != 1 {
		t.Fatalf("unreduced particle alpha = %g, want 1", p.Alpha)
	}
}

func TestEmitter3DReduceFlashesLimitsBurstsAndDesaturatesRed(t *testing.T) {
	reduce := true
	e := &particles.Emitter3D{
		MaxParticles:  100,
		LifetimeMin:   5 * time.Second,
		LifetimeMax:   5 * time.Second,
		Color:         core.RGB(0xff0000),
		ReduceFlashes: func() bool { return reduce },
		Seed:          19,
	}
	for range 8 {
		e.Burst(3)
		e.Step(125 * time.Millisecond)
	}
	if got := e.Count(); got != 9 {
		t.Fatalf("Emitter3D 8 bursts/s under ReduceFlashes emitted %d particles, want 9 (3 bursts of 3)", got)
	}
	p := e.Particle(0)
	if p.Alpha > particles.ReducedFlashAlpha+1e-6 {
		t.Fatalf("Emitter3D reduced alpha = %g, want <= %g", p.Alpha, particles.ReducedFlashAlpha)
	}
	r, g, b, _ := p.Color.Components()
	if math.Abs(r-g) > 0.01 || math.Abs(g-b) > 0.01 {
		t.Fatalf("Emitter3D saturated red was not desaturated: (%g, %g, %g)", r, g, b)
	}
}
