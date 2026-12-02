//go:build release

package gamedebug

import (
	"errors"
	"io"
)

var releaseVLog VLog

// VLog is a zero-cost stub in release builds.
type VLog struct{}

// NewVLog returns a no-op VLog in release builds.
func NewVLog(int) *VLog { return &releaseVLog }

// Log is a no-op in release builds.
func (*VLog) Log(uint64, string, string, VLogLevel, string) {}

// Logf is a no-op in release builds.
func (*VLog) Logf(uint64, string, string, VLogLevel, string, ...any) {}

// Snapshot is a no-op in release builds; it does not call the Category.
func (*VLog) Snapshot(uint64, string, Category) {}

// Shape is a no-op in release builds.
func (*VLog) Shape(uint64, string, string, [][3]float32) {}

// ShapeWith is a no-op in release builds.
func (*VLog) ShapeWith(VLogShape) {}

// Line is a no-op in release builds.
func (*VLog) Line(uint64, string, [3]float32, [3]float32) {}

// Arrow is a no-op in release builds.
func (*VLog) Arrow(uint64, string, [3]float32, [3]float32) {}

// Circle is a no-op in release builds.
func (*VLog) Circle(uint64, string, [3]float32, float32) {}

// Box is a no-op in release builds.
func (*VLog) Box(uint64, string, [3]float32, [3]float32) {}

// Path is a no-op in release builds.
func (*VLog) Path(uint64, string, [][3]float32) {}

// Text is a no-op in release builds.
func (*VLog) Text(uint64, string, [3]float32, string) {}

// Entries always returns nil in release builds.
func (*VLog) Entries(string, string, uint64, uint64) []VLogEntry { return nil }

// FilterEntries always returns nil in release builds.
func (*VLog) FilterEntries(string, string, VLogLevel, uint64, uint64) []VLogEntry { return nil }

// Shapes always returns nil in release builds.
func (*VLog) Shapes(string, uint64, uint64) []VLogShape { return nil }

// Entities always returns nil in release builds.
func (*VLog) Entities() []string { return nil }

// Categories always returns nil in release builds.
func (*VLog) Categories() []string { return nil }

// StepRange always returns 0, 0, false in release builds.
func (*VLog) StepRange() (minStep, maxStep uint64, ok bool) { return 0, 0, false }

// Clear is a no-op in release builds.
func (*VLog) Clear() {}

// Len always reports 0, 0 in release builds.
func (*VLog) Len() (entries, shapes int) { return 0, 0 }

// WriteJSONL is a no-op in release builds.
func (*VLog) WriteJSONL(io.Writer) error { return nil }

// LoadJSONL always fails in release builds, which compile the visual log out.
func (*VLog) LoadJSONL(io.Reader) error {
	return errors.New("gamedebug: the visual log is compiled out under -tags release")
}

// ReadVLog always fails in release builds, which compile the visual log out.
func ReadVLog(io.Reader) ([]VLogEntry, []VLogShape, error) {
	return nil, nil, errors.New("gamedebug: the visual log is compiled out under -tags release")
}

// String always returns an empty string in release builds.
func (*VLog) String() string { return "" }
