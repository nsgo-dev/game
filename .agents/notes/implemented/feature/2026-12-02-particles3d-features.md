# Agent Note: 3D particle simulation, GPU packing, sub-emitter budgets, and YAML format

Status: implemented

## Problem

`particles.Emitter3D` previously covered only basic 3D shapes, gravity, drag, billboard quads, and a single untiled texture, leaving 3D effects without sub-emitters, collision, attractors, turbulence, velocity-over-life curves, trails, flipbook atlases, mesh particles, or mesh-surface emission (#1377). Extending `Emitter3D` had to preserve four invariants simultaneously:

1. **No import cycles or 2D binary bloat**: `pkg/render3d` already imports `pkg/particles` (for `particles.Curve` and `particles.ColorCurve` in `render3d.Trail`), and 2D games such as `examples/caverun` import `pkg/particles`. Pulling `pkg/render3d`, `pkg/world3d`, or `pkg/physics3d` into `pkg/particles` would create an import cycle and inflate 2D binaries.
2. **Full backward compatibility**: `Shape3D` and `Particle3D` must remain comparable structs, `ParticleInstanceStride` must remain 40 bytes, and emitters that do not enable new features must draw the exact same PRNG sequence and produce identical instances.
3. **Zero steady-state allocations and bomb safety**: stepping and packing 10,000 particles must stay allocation-free, and recursive sub-emitters must never trigger unbounded OOM growth or teleport earlier `SpaceLocal` children (mirroring [2D local-space sub-emitter anchoring](../bug-fix/2026-11-28-particles-subemitter-local-space-anchor.md)).
4. **Deterministic versioned YAML with JSON Schema**: every author-facing 3D setting must round-trip losslessly under `version: 1` with unknown fields, null values, non-finite floats, invalid dimensions, and excessive nesting refused.

## Decision

Keep the deterministic, seeded SoA CPU simulator in `pkg/particles` and extend `Emitter3D`, `Emitter3DConfig`, `gpu3d.go`, `format3d.go`, and `schema3d.go`, paired with thin zero-cycle bridge helpers in `pkg/render3d/particles.go`:

- **Cycle-free boundaries**:
  - `particles.HeightField3D` declares `HeightAt(x, z float32) (float32, bool)` and `NormalAt(x, z float32) math3d.Vec3`, which `*world3d.Heightmap` satisfies directly with no adapter or import.
  - `particles.Collider3D.Raycast` accepts `func(from, to math3d.Vec3, radius float32) (hit bool, hitPos, normal math3d.Vec3)` so callers can connect `physics3d` without importing `pkg/physics3d`.
  - `particles.NewMeshSurface3D` / `EmitFromTriangles` and `particles.AppendMeshInstances` (84-byte `ParticleMeshInstanceStride` matching `render3d.InstanceStride`) live in `pkg/particles`, while `render3d.EmitFromMesh` and `render3d.UploadParticleInstances` in `pkg/render3d/particles.go` adapt `render3d.Mesh` and `render3d.InstanceBuffer`.
- **Comparable value types and opt-in GPU layouts**:
  - `Shape3D` stores points and mesh-surface state behind unexported pointers (`*shape3DPointsData`, `*shape3DMeshData`), keeping `Shape3D` comparable.
  - The default 40-byte `ParticleInstanceStride`, `ParticleVertexLayouts`, and `ParticleWGSL`/`ParticleTexturedWGSL` stay unchanged. Flipbook UV sub-rects use the opt-in 56-byte `ParticleFlipbookInstanceStride` + `ParticleFlipbookTexturedWGSL` (`Flipbook: true` on `ParticlePipelineOptions` and `GPUParticles3DOptions`). Mesh particles use the 84-byte `ParticleMeshInstanceStride` (`GPUMeshParticles3D` / `ParticleMeshWGSL` or `render3d.InstanceBuffer`). 3D ribbon and tube trails use the 36-byte `Trail3DVertexStride` matching `render3d.TrailVertexStride` (`GPUParticleTrails3D` / `ParticleTrail3DWGSL`).
- **Deterministic simulation and sub-emitter caps**:
  - Velocity-over-life forces (`OrbitVelocity`, `RadialAccel`, `TangentialAccel`, `Damping`) are `FloatCurve`s evaluated over normalized age `t` (distinct from 2D's per-particle spawn ranges in [Deterministic 2D particle forces](./2026-11-29-particles-2d-forces.md)). `OrbitVelocity` uses Rodrigues rotation around the emitter axis to preserve exact circular orbit radius without Euler drift.
  - `Turbulence3D` computes a divergence-free curl of three seeded quintic Hermite value-noise potentials using exact analytical gradients in one 8-corner lattice lookup per potential.
  - Sub-emitters support `atStart`, `atEnd`, `atCollision`, and `constant` (per-particle accumulators swapped in lockstep on removal). Nesting is hard-capped at `maxSubEmitterDepth3D = 4` (both at runtime and in YAML), and a stack-allocated `subEmitterBudget` passed through `stepWithBudget` / `emitBatchWithBudget` enforces `MaxTotalParticles` (defaulting to `max(MaxParticles*4, 16384)` for sub-emitter trees) with zero heap allocations. `SpaceLocal` sub-emitters record per-particle trigger anchors so later triggers never shift earlier live children.
  - `Flipbook.RandomStart` and `AngularVelocityMin`/`Max` consume PRNG draws only when enabled, preserving exact PRNG sequences for existing configs.
- **Versioned YAML and JSON Schema**:
  - `Emitter3DDoc` is registered in `tools/gameschema` at `particles.Schema3DURL` (`https://nsgo.games/schemas/particles3d.v1.json`) and checked against `pkg/particles/testdata/sparks3d.particles3d.yaml` and `docs/{en,zh}/formats.md` (`<!-- format: particles#3d -->`).

## Alternatives considered

- **Move `Emitter3D` into `pkg/render3d` or a new `pkg/particles3d` package**: would let 3D particles import `render3d.Mesh` and `world3d.Heightmap` directly, but `Emitter3D` and `GPUParticles3D` already exist as exported API in `pkg/particles`, so moving them would break existing callers and split particle formats across two packages.
- **Expand `ParticleInstanceStride` from 40 to 56 bytes unconditionally**: would avoid a second billboard shader variant, but breaks existing custom pipelines built against `ParticleVertexLayouts()`, increases instance upload bandwidth by 40% for non-flipbook emitters, and fails `apidiffcheck`.
- **Finite-difference curl noise for turbulence**: simpler to write than analytical gradients, but requires 6× as many lattice evaluations per particle and degrades 10k-particle frame time.

## Consequences

- **Benefits**:
  - Every 3D feature runs deterministically on both CPU and GPU paths (WebGL 2 / OpenGL ES 3.0 / Metal / Vulkan / D3D11 / WebGPU) without compute shaders.
  - Zero breaking API changes (`apidiffcheck` clean), zero import cycles, zero `init()` hooks, and zero steady-state allocations across all 10k-particle benchmarks (`0.29–2.02 ms/frame` on Apple Silicon).
  - Software-renderer golden tests verify sub-emitters on death, plane bounce, attractors, 4-frame flipbook sampling, instanced mesh particles, and ribbon/tube trails.
- **Costs**:
  - Callers connecting `render3d.Mesh` or `render3d.InstanceBuffer` use the thin `render3d.EmitFromMesh` / `render3d.UploadParticleInstances` helpers rather than passing `render3d` types directly to `pkg/particles`.
  - Flipbook billboards opt in via `Flipbook: true` on `ParticlePipelineOptions` and `GPUParticles3DOptions` to keep the 40-byte non-flipbook fast path intact.
