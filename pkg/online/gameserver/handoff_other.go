//go:build !unix

package gameserver

import (
	"context"
	"net"
)

// Inherited always returns (nil, false) on platforms that do not support Unix
// descriptor-passing upgrades or systemd socket activation.
func Inherited(string) (net.Listener, bool) {
	return nil, false
}

// SignalReady waits for h.Ready (when non-nil) to report true and returns nil.
// Descriptor handoff is unsupported on this platform.
func (h *Handoff) SignalReady(ctx context.Context) error {
	var readyFn func() bool
	if h != nil {
		readyFn = h.Ready
	}
	return waitReady(ctx, readyFn)
}

// Upgrade returns ErrUpgradeUnsupported on platforms that do not support Unix
// descriptor-passing upgrades (such as Windows and WebAssembly).
func (h *Handoff) Upgrade(context.Context) error {
	return ErrUpgradeUnsupported
}
