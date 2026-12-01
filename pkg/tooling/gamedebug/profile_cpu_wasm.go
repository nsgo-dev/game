//go:build !release && (js || wasip1)

package gamedebug

import (
	"io"
	"time"
)

// ProfileCPU reports ErrCPUProfileUnsupported on WebAssembly targets where Go runtime CPU sampling is unavailable.
func ProfileCPU(time.Duration) ([]byte, error) {
	return nil, ErrCPUProfileUnsupported
}

// StartCPUProfile reports ErrCPUProfileUnsupported on WebAssembly targets where Go runtime CPU sampling is unavailable.
func StartCPUProfile(io.Writer) error {
	return ErrCPUProfileUnsupported
}

// StopCPUProfile is a no-op on WebAssembly targets.
func StopCPUProfile() {}
