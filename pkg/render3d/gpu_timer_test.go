package render3d

import "testing"

func TestGPUTimerLedger(t *testing.T) {
	timer := NewGPUTimer()
	timer.Begin("opaque")
	timer.End("opaque")
	if len(timer.Last()) != 1 || timer.Last()[0].Label != "opaque" {
		t.Fatal(timer.Last())
	}
}

func TestGPUTimerNextFrameKeepsOneFrame(t *testing.T) {
	var timer GPUTimer // the zero value must not panic
	for frame := uint64(0); frame < 3; frame++ {
		timer.Begin("shadows")
		timer.End("shadows")
		timer.Begin("opaque")
		timer.End("opaque")
		timer.End("never-begun")
		got := timer.Last()
		if len(got) != 2 || got[0].Label != "shadows" || got[1].Label != "opaque" || got[0].Frame != frame || got[1].Frame != frame {
			t.Fatalf("frame %d passes = %v", frame, got)
		}
		timer.NextFrame()
	}
	if got := timer.Last(); len(got) != 0 {
		t.Fatalf("passes after NextFrame = %v, want none", got)
	}
	if cap(timer.passes) > 2 {
		t.Fatalf("ledger grew to capacity %d across frames", cap(timer.passes))
	}
}
