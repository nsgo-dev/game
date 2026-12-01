//go:build release

package gamedebug

import (
	"io"
	"time"
)

// ProfileCPU is a no-op in release builds.
func ProfileCPU(time.Duration) ([]byte, error) { return nil, nil }

// ProfileHeap is a no-op in release builds.
func ProfileHeap() ([]byte, error) { return nil, nil }

// StartCPUProfile is a no-op in release builds.
func StartCPUProfile(io.Writer) error { return nil }

// StopCPUProfile is a no-op in release builds.
func StopCPUProfile() {}

// WriteHeapProfile is a no-op in release builds.
func WriteHeapProfile(io.Writer) error { return nil }

// Summarize is a no-op in release builds.
func Summarize([]byte, int) (ProfileSummary, error) { return ProfileSummary{}, nil }
