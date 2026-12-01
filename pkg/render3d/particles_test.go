package render3d_test

import (
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/particles"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gpu"
)

func TestEmitFromMeshAndUploadParticleInstances(t *testing.T) {
	boxMesh := unitBoxMesh()
	shape := render3d.EmitFromMesh(boxMesh)
	if shape.String() != "mesh" || shape.Surface() == nil || shape.Surface().TriangleCount() == 0 {
		t.Fatalf("EmitFromMesh produced invalid shape: %s surf=%v", shape.String(), shape.Surface())
	}

	e := particles.NewEmitter3D(particles.Emitter3DConfig{
		Shape:        shape,
		SpeedMin:     1,
		SpeedMax:     1,
		MaxParticles: 64,
		LifetimeMin:  time.Second,
		LifetimeMax:  time.Second,
		Color:        core.RGBA(0x44cc88, 1),
		Seed:         1377,
	})
	e.Burst(32)
	for i := range e.Count() {
		p := e.Particle(i)
		// Every spawned point on unit box lies on a face (max(|x|,|y|,|z|) == 0.5).
		maxCoord := max(abs32(p.Position.X), max(abs32(p.Position.Y), abs32(p.Position.Z)))
		if abs32(maxCoord-0.5) > 1e-3 {
			t.Fatalf("particle %d pos %v not on unit box surface", i, p.Position)
		}
	}

	// Upload particle transforms into render3d.InstanceBuffer and draw instanced via GPUMesh.DrawInstanced.
	sr := gpu.NewSoftwareRenderer(32, 32, gpu.FormatDepth24Plus)
	t.Cleanup(sr.Close)
	dev := sr.Device()

	gpuMesh, err := render3d.UploadMesh(nil, dev, boxMesh, render3d.MeshUpload{Label: "particle-box"})
	if err != nil {
		t.Fatalf("UploadMesh: %v", err)
	}
	t.Cleanup(func() { _ = gpuMesh.Close() })

	instBuf, err := render3d.NewInstanceBuffer(nil, dev, render3d.InstanceBufferOptions{Capacity: 16})
	if err != nil {
		t.Fatalf("NewInstanceBuffer: %v", err)
	}
	t.Cleanup(func() { _ = instBuf.Close() })

	if err := render3d.UploadParticleInstances(instBuf, e); err != nil {
		t.Fatalf("UploadParticleInstances: %v", err)
	}
	if instBuf.Count() != 32 {
		t.Fatalf("InstanceBuffer.Count = %d, want 32", instBuf.Count())
	}

	// Verify ParticleMeshData builds a valid GPUMeshParticles3D too.
	mp, err := particles.NewGPUMeshParticles3D(nil, dev, render3d.ParticleMeshData(boxMesh), particles.GPUMeshParticles3DOptions{Capacity: 16})
	if err != nil {
		t.Fatalf("NewGPUMeshParticles3D: %v", err)
	}
	t.Cleanup(func() { _ = mp.Close() })
	if err := mp.Upload(e); err != nil {
		t.Fatalf("GPUMeshParticles3D.Upload: %v", err)
	}
	if mp.Count() != 32 {
		t.Fatalf("GPUMeshParticles3D.Count = %d, want 32", mp.Count())
	}

	// Verify empty emitter resets count cleanly.
	e.Clear()
	if err := render3d.UploadParticleInstances(instBuf, e); err != nil {
		t.Fatalf("UploadParticleInstances(empty): %v", err)
	}
	if instBuf.Count() != 0 {
		t.Fatalf("InstanceBuffer.Count after Clear = %d, want 0", instBuf.Count())
	}

	_ = math3d.Vec3Zero()
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
