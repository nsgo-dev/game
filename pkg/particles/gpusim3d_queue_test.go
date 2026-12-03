package particles

import (
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/nsgo/gpu"
)

// TestGPUEmitter3DSpawnQueueHoldsOneRecordPerSlot steps an emitter for many lifetimes without simulating, as a game that skips an off-screen effect's Prepare would, and checks Simulate then uploads at most one spawn record per slot, so the spawn buffer never outgrows MaxParticles records and the binding limit ValidateGPUConfig3D checks.
func TestGPUEmitter3DSpawnQueueHoldsOneRecordPerSlot(t *testing.T) {
	cfg := Emitter3DConfig{
		Simulation:   SimulationGPU,
		MaxParticles: 100,
		Rate:         5000,
		LifetimeMin:  20 * time.Millisecond,
		LifetimeMax:  40 * time.Millisecond,
		Seed:         1639,
	}
	sr := gpu.NewSoftwareRenderer(16, 16, gpu.FormatUndefined)
	g, err := NewGPUEmitter3D(nil, sr.Device(), cfg, GPUEmitter3DOptions{})
	if err != nil {
		t.Fatalf("NewGPUEmitter3D: %v", err)
	}
	defer g.Close()
	for range 120 {
		g.Step(10 * time.Millisecond)
	}
	if queued := len(g.spawnBytes) / gpuSimSpawnStride; queued <= cfg.MaxParticles {
		t.Fatalf("queued %d spawn records, want more than MaxParticles so slots were reused", queued)
	}
	enc := sr.Device().BeginEncoder()
	cp := enc.BeginComputePass()
	g.compactSpawns()
	if queued := len(g.spawnBytes) / gpuSimSpawnStride; queued > cfg.MaxParticles {
		t.Fatalf("after compaction %d spawn records remain, want at most %d", queued, cfg.MaxParticles)
	}
	if err := g.Simulate(cp, math3d.Vec3Right(), math3d.Vec3Up()); err != nil {
		t.Fatalf("Simulate: %v", err)
	}
	cp.End()
	sr.Device().Submit(enc.Finish())
	sr.WaitIdle()
	if err := sr.LastError(); err != nil {
		t.Fatalf("software renderer: %v", err)
	}
	if g.spawnCap > max(cfg.MaxParticles, gpuSimWorkgroup) {
		t.Fatalf("spawn buffer holds %d records, want at most MaxParticles", g.spawnCap)
	}
	for slot, rec := range g.pending {
		if rec != -1 {
			t.Fatalf("slot %d still names queued record %d after Simulate", slot, rec)
		}
	}
}
