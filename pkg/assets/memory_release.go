//go:build release

package assets

import "github.com/nsgo-dev/nsgo/core"

type memoryState struct{}

// WithMemoryTracker is a no-op in release builds.
func WithMemoryTracker(MemoryTracker) Option { return func(*Manager) {} }

// WithOnBudget is a no-op in release builds.
func WithOnBudget(func(group string, err error)) Option { return func(*Manager) {} }

func prefetchImage(cx *core.Scope, src core.ImageSource, done func(core.Size, bool)) {
	cx.PrefetchImage(src, func(ok bool) { done(core.Size{}, ok) })
}

func (*Manager) trackAtlasMemory(*Group, assetSpec)                           {}
func (*Manager) trackImageMemory(*Group, assetSpec, core.Size)                {}
func (*Manager) trackSoundMemory(*Group, assetSpec)                           {}
func (*Manager) trackBytesMemory(*Group, assetSpec)                           {}
func (*Manager) trackCustomMemory(*Group, assetSpec, any, int64, int64, bool) {}
func (*Manager) trackResourceMemory(*Group, assetSpec, int64)                 {}
func (*Manager) trackReloadedMemory(*Group, assetSpec)                        {}
func (*Manager) releaseGroupMemory(string)                                    {}
