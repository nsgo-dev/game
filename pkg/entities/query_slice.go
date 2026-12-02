package entities

import "time"

// Slice identifies the deterministic time slice a system registered with Scheduler.Slices runs in, and the dt accumulated since that slice last ran.
type Slice struct {
	// Index is the slice due in the current step, in [0, Count).
	Index int
	// Count is the slice count k; 1 means the system is not sliced and every entity is due.
	Count int
	// Delta is the dt summed over the steps since this slice last ran, including the current step. Consecutive Delta values of one slice together cover every step that slice waited through.
	Delta time.Duration
}

// Slice returns the time slice of the system currently running in Scheduler.Step or Scheduler.StepPaused, or a Slice with Count 1 outside a system run.
func (w *World) Slice() Slice {
	if w == nil || w.slice.Count < 1 {
		return Slice{Count: 1}
	}
	return w.slice
}

// SliceOf returns the stable time slice of e for count slices, in [0, count).
//
// It hashes the generational handle with a fixed 64-bit mixing function, so the same live entity always maps to the same slice, destroying an entity never moves another entity between slices, two runs with identical spawns produce identical slices, and new spawns spread over the slices. count <= 1 always returns 0. SliceOf does not allocate.
func SliceOf(e Entity, count int) int {
	if count <= 1 {
		return 0
	}
	x := uint64(e)
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return int(x % uint64(count))
}

// Each1Slice visits entities carrying A whose stable SliceOf handle belongs to the slice returned by World.Slice, passing the slice's accumulated dt to fn.
// It is Each1 with slice membership and dt, and keeps Each1's deterministic order and zero heap allocations.
//
// The component pointers and the dt are valid only during the callback, with the same store-growth rules as Each1.
func Each1Slice[A any](w *World, fn func(Entity, *A, time.Duration) bool) {
	sl := w.Slice()
	Each1(w, func(e Entity, a *A) bool {
		if sl.Count > 1 && SliceOf(e, sl.Count) != sl.Index {
			return true
		}
		return fn(e, a, sl.Delta)
	})
}

// Each2Slice visits entities carrying A and B whose stable SliceOf handle belongs to the slice returned by World.Slice, passing the slice's accumulated dt to fn.
// It keeps Each2's smallest-store deterministic traversal and zero heap allocations.
func Each2Slice[A, B any](w *World, fn func(Entity, *A, *B, time.Duration) bool) {
	sl := w.Slice()
	Each2(w, func(e Entity, a *A, b *B) bool {
		if sl.Count > 1 && SliceOf(e, sl.Count) != sl.Index {
			return true
		}
		return fn(e, a, b, sl.Delta)
	})
}

// Each3Slice visits entities carrying A, B and C whose stable SliceOf handle belongs to the slice returned by World.Slice, passing the slice's accumulated dt to fn.
// It keeps Each3's smallest-store deterministic traversal and zero heap allocations.
func Each3Slice[A, B, C any](w *World, fn func(Entity, *A, *B, *C, time.Duration) bool) {
	sl := w.Slice()
	Each3(w, func(e Entity, a *A, b *B, c *C) bool {
		if sl.Count > 1 && SliceOf(e, sl.Count) != sl.Index {
			return true
		}
		return fn(e, a, b, c, sl.Delta)
	})
}
