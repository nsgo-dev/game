//go:build release

package render3d

import "github.com/nsgo-dev/nsgo/gpu"

// FrameCaptureEnabled reports whether 3D frame capture is enabled in this build (false under -tags release).
func FrameCaptureEnabled() bool { return false }

// NewFrameCapture creates a zero-cost no-op [FrameCapture] in release builds.
func NewFrameCapture() *FrameCapture { return &FrameCapture{currentPass: -1} }

// Arm is a no-op in release builds.
func (fc *FrameCapture) Arm(FrameCaptureOptions) {}

// Disarm is a no-op in release builds.
func (fc *FrameCapture) Disarm() {}

// Armed always returns false in release builds.
func (fc *FrameCapture) Armed() bool { return false }

// Active always returns false in release builds.
func (fc *FrameCapture) Active() bool { return false }

// MaxDraws always returns 0 in release builds.
func (fc *FrameCapture) MaxDraws() int { return 0 }

// SetOnComplete is a no-op in release builds.
func (fc *FrameCapture) SetOnComplete(func(*CapturedFrame)) {}

// BeginFrame is a no-op in release builds.
func (fc *FrameCapture) BeginFrame(int, int) {}

// BeginPass is a no-op in release builds and returns -1.
func (fc *FrameCapture) BeginPass(string, string, CapturedTarget, *gpu.Texture, bool) int { return -1 }

// RecordDraw is a no-op in release builds and always returns true.
func (fc *FrameCapture) RecordDraw(CapturedDraw) bool { return true }

// EndPass is a no-op in release builds.
func (fc *FrameCapture) EndPass() {}

// SetPassTimings is a no-op in release builds.
func (fc *FrameCapture) SetPassTimings([]PassTime) {}

// CapturePassTarget is a no-op in release builds.
func (fc *FrameCapture) CapturePassTarget(*gpu.Device, int, *gpu.Texture, bool) {}

// FinishFrame is a no-op in release builds.
func (fc *FrameCapture) FinishFrame(*gpu.Device) {}

// Last always returns nil in release builds.
func (fc *FrameCapture) Last() *CapturedFrame { return nil }

// JSON always returns (nil, nil) in release builds.
func (fc *FrameCapture) JSON() ([]byte, error) { return nil, nil }
