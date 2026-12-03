package gameui

import "strings"

// PointerFilter controls whether a widget consumes a pointer press.
type PointerFilter uint8

const (
	// PointerStop reports a hit and stops it from reaching the widget's parents and the world.
	PointerStop PointerFilter = iota
	// PointerPass reports a hit and lets it continue to the widget's parents and the world.
	PointerPass
	// PointerIgnore does not report a hit at all.
	PointerIgnore
)

// ParsePointerFilter parses the screen-file spelling of a pointer filter.
// Empty values use PointerStop for compatibility with the zero value.
func ParsePointerFilter(value string) (PointerFilter, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "stop":
		return PointerStop, true
	case "pass":
		return PointerPass, true
	case "ignore":
		return PointerIgnore, true
	default:
		return PointerStop, false
	}
}

// ShouldConsume reports whether a hit should stop propagation to the world, which only PointerStop does, matching ResolvePointerFilter.
func (f PointerFilter) ShouldConsume() bool { return f == PointerStop }

// PointerResult describes a widget hit and whether it should continue to its parent.
type PointerResult struct {
	Hit      bool
	Consumed bool
}

type pointerFilterWidget interface {
	pointerFilter() PointerFilter
	pointerFilterEnabled() bool
}

// ResolvePointerFilter applies a widget filter to a hit. Ignore does not claim
// the pointer, Pass reports the hit without consuming it, and Stop consumes it.
func ResolvePointerFilter(filter PointerFilter, hit bool) PointerResult {
	if !hit || filter == PointerIgnore {
		return PointerResult{}
	}
	return PointerResult{Hit: true, Consumed: filter == PointerStop}
}
