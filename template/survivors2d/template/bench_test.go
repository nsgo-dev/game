package main

import (
	"math"
	"testing"
	"time"
)

// lateGameEnemies is how many enemies the late-game benchmark keeps alive, the stage's live cap.
const lateGameEnemies = 1500

// lateGame returns a run ten minutes in: the hero holds every weapon at its last rank and the field holds lateGameEnemies enemies spread around it, most of them off screen, as the stage's spawn ring leaves them. Its enemies are too tough to die, so every step does the same work.
func lateGame(t testing.TB) *world {
	t.Helper()
	w := newTestWorld(t)
	for _, id := range []string{"wand", "ember", "blades", "might"} {
		for w.drafter.Rank(id) < 5 {
			if err := w.take(id); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := w.take("storm"); err != nil {
		t.Fatal(err)
	}
	w.hero.hp = 1e9
	w.hero.maxHP = 1e9
	kinds := []string{"bat", "slime", "brute"}
	for i := range lateGameEnemies {
		k, _ := w.data.enemies.kind(kinds[i%len(kinds)])
		tough := *k
		tough.HP = 1e12
		// Spread over a disc whose area grows with the count, denser near the hero, as a horde closing in is.
		a := float64(i) * 2.399963
		r := 40 + 560*math.Sqrt(float64(i)/lateGameEnemies)
		e := w.pool.Acquire()
		w.serial++
		x, y := float32(r*math.Cos(a)), float32(r*math.Sin(a))
		*e = enemy{kind: &tough, x: x, y: y, prevX: x, prevY: y, hp: tough.HP, serial: w.serial}
		w.enemies = append(w.enemies, e)
	}
	w.elapsed = 9 * time.Minute
	// Hold the director at the cap, so the benchmark measures the horde rather than spawning.
	w.director.SetMaxLive(lateGameEnemies)
	w.index()
	return w
}

// circling walks the hero in a slow circle, so the camera, the LOD bands and the spawn ring move as they do in play.
func circling(i int) controls {
	a := float64(i) * 0.01
	return controls{MoveX: float32(math.Cos(a)), MoveY: float32(math.Sin(a))}
}

// BenchmarkLateGameStep measures one step of the late game: 1500 enemies walking with LOD and separation, three weapons hitting them through the broad phase, and the bolts in flight.
func BenchmarkLateGameStep(b *testing.B) {
	w := lateGame(b)
	for i := range 600 {
		w.step(step, circling(i))
	}
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		w.step(step, circling(i))
		i++
	}
}

// TestLateGameStepAllocatesNothing holds the late game to no allocations per step once warm, so a phone's garbage collector stays idle through the busiest minute of a run.
func TestLateGameStepAllocatesNothing(t *testing.T) {
	w := lateGame(t)
	i := 0
	for ; i < 600; i++ {
		w.step(step, circling(i))
	}
	allocs := testing.AllocsPerRun(120, func() {
		w.step(step, circling(i))
		i++
	})
	if allocs != 0 {
		t.Fatalf("a late-game step allocates %v times", allocs)
	}
}

// lateGameStepBudget is the most a late-game step may take on the machine running the tests. A low-end Android phone, the device quality.Classify starts at the Low preset, runs the simulation about four times slower than a desktop or CI runner, and its 60 Hz frame of 16.7 ms must also fit drawing; this budget keeps the simulation to about a quarter of that frame there.
const lateGameStepBudget = 4 * time.Millisecond

// TestLateGameStepFitsTheBudget times late-game steps in batches and fails when even the fastest batch exceeds lateGameStepBudget, as other work on a shared runner slows some batches but rarely all. It is skipped in -short mode and under the race detector, where timings mean nothing.
func TestLateGameStepFitsTheBudget(t *testing.T) {
	if testing.Short() || raceEnabled {
		t.Skip("timing skipped in -short mode and under the race detector")
	}
	w := lateGame(t)
	for i := range 600 {
		w.step(step, circling(i))
	}
	const runs, batch = 15, 20
	best := time.Duration(math.MaxInt64)
	for r := range runs {
		start := time.Now()
		for i := range batch {
			w.step(step, circling(600+r*batch+i))
		}
		best = min(best, time.Since(start)/batch)
	}
	t.Logf("late-game step: %v at best over %d enemies", best, len(w.enemies))
	if best > lateGameStepBudget {
		t.Fatalf("a late-game step takes %v, above the %v budget", best, lateGameStepBudget)
	}
}
