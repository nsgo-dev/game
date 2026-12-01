//go:build release

package startuptime

import "time"

// MarkFirstUpdate is a no-op in release builds.
func MarkFirstUpdate() {}

// MarkFirstDraw is a no-op in release builds.
func MarkFirstDraw() {}

// MarkPlayable is a no-op in release builds.
func MarkPlayable() {}

// MarkFirstGroup is a no-op in release builds.
func MarkFirstGroup(string, time.Duration) {}

// Current returns an empty snapshot in release builds.
func Current() Snapshot { return Snapshot{} }
