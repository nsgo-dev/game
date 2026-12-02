//go:build release

package gamedebug

import "github.com/nsgo-dev/nsgo/core"

// HandleTouch is a no-op in release builds.
func (*Overlay) HandleTouch(core.TouchEvent) bool { return false }

// WrapView returns child directly in release builds so no debug wrapper is mounted.
func (*Overlay) WrapView(_ *core.Scope, child core.Node) core.Node { return child }

// RegisterCategory is a no-op in release builds.
func (*Overlay) RegisterCategory(Category) {}

// UnregisterCategory is a no-op in release builds.
func (*Overlay) UnregisterCategory(string) bool { return false }

// Categories always returns nil in release builds.
func (*Overlay) Categories() []Category { return nil }

// SetPickedEntity is a no-op in release builds.
func (*Overlay) SetPickedEntity(string) {}

// PickedEntity always returns "" in release builds.
func (*Overlay) PickedEntity() string { return "" }

// RefreshCategories is a no-op in release builds.
func (*Overlay) RefreshCategories() {}

// CategorySnapshots always returns nil in release builds.
func (*Overlay) CategorySnapshots() []CategorySnapshot { return nil }

// DrawCategories is a no-op in release builds.
func (*Overlay) DrawCategories(*core.Drawing) {}

// VLog returns a no-op VLog in release builds.
func (*Overlay) VLog() *VLog { return &releaseVLog }

// DrawVLog is a no-op in release builds.
func (*Overlay) DrawVLog(*core.Drawing, string, uint64, core.Color) {}
