package main

import (
	"testing"
	"time"
)

// BenchmarkRunStep records the fixed-step CPU cost of the one-touch loop. It intentionally resets at game over so a long benchmark exercises the same retry path that a player uses without loading another scene.
func BenchmarkRunStep(b *testing.B) {
	r := newRun(defaultDifficulty())
	dt := time.Second / 60
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if r.GameOver {
			r.Reset()
		}
		r.Step(dt)
	}
}
