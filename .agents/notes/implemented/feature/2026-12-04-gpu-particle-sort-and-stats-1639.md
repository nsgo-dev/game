# Agent Note: GPU particle emitters sort in compute shaders and report counts in RenderStats

Status: implemented

## Problem

`GPUEmitter3D` ([the compute simulator](2026-12-03-gpu-particle-simulator-1639.md)) packed slots in slot order, so an alpha-blended `simulation: gpu` effect drew unsorted while the same file on the CPU fallback drew sorted by `Emitter3D.SortByDepth`. Games also had no way to see how many particles a frame drew, or how many of them ran in compute shaders, next to the rest of `render3d.RenderStats`.

## Decision

- `GPUEmitter3D` sorts exactly when the CPU path does: every blend but `additive` (`gpuSorts`). `Simulate(pass, camPos, camForward, camRight, camUp)` records, after the queued steps and before `pack`, a `sort_keys` dispatch and the stages of a bitonic sort, so the CPU still never reads particle data back.
- `sort_keys` writes one `(key, slot)` pair per entry of the slot count padded to a power of two. The key is the depth along the normalized camera forward axis, mapped as `float32SortKeyDesc` maps it so ascending keys run back to front; dead slots and padding take `0xffffffff`. Pairs compare by key, then slot, so the order is total and the same on every device, and `pack` writes output instance `i` from slot `keys[i].y`: live particles first, back to front, dead slots after.
- Each `sort_step` stage reads its `(k, j)` from one uniform buffer written once at creation, one aligned stride per stage, bound at its offset by a bind group of its own; the stages depend only on the capacity, so `Simulate` writes nothing for them. 200,000 slots pad to 262,144 and take 171 stages.
- Additive emitters keep slot order and bind a one-pair placeholder for the keys binding, which the shared layout needs.
- `ValidateGPUConfig3D` also refuses, naming `maxParticles`, a sorted capacity whose padded sort needs more workgroups than the device dispatches, suggesting the largest power of two that fits or `blend: additive`. Every limit refusal suggests the largest capacity that passes all the checks, so a sorted effect over the slots' own dispatch limit is pointed straight at the power of two rather than at a value the sort then refuses. The pairs (8 bytes each, under twice the slots) always fit the storage binding the 64-byte spawn records already passed, so that limit needs no second check. The limit checks moved into `validateGPULimits3D(gpu.Limits, cfg)` so tests can pass limits the software renderer does not have.
- `render3d.RenderStats` gains `Particles` and `GPUParticles`, summed by `Add` and printed by `Summary` as `particles=N (gpu=M)`. `render3d.ParticleStats(emitters...)` fills them from `SimulatedEmitter3D`s, with one transparent draw per emitter that draws and two triangles and four vertices per drawn instance, from the new `SimulatedEmitter3D.DrawnInstances` (every slot on the GPU, as `Draw` draws them all, and the uploaded count on the CPU). Particles stay out of `TotalItems` and `VisibleItems`, which count queue items. The MCP mirror `PerfRender3DStats` carries both counts as `particles` and `gpu_particles`.

## Constraints from NSGo

- NSGo's software renderer does not evaluate WGSL's `~`: `shaderir.ComplementOp` has no case in the unary switch of `internal/driver/gpu_software.go` (nsgo v0.4.1), so it yields zero and every live particle keyed 0 under `nsgotest`. `depth_key_desc` complements with `^ 0xffffffffu` instead; the GPU backends would have run `~` correctly.

## Alternatives considered

- A per-definition `sort` field: rejected, as the CPU path has none and games switch simulators by data; an effect that does not need order sets `blend: additive`.
- Sorting live particles only after a compaction pass: needs a GPU counter the CPU cannot read without a readback, and the draw still covers every slot until NSGo has indirect draw.
- Local bitonic stages in workgroup shared memory for small `j`: fewer dispatches, but more shader code than this first version needs; possible later if the 171 dispatches show up in GPU timing.
- A uniform buffer per stage, like the per-op pool: one buffer with offsets is fewer objects and written once.
- Counting particle memory in `BufferBytes`: `Add` takes the maximum of resident memory rather than summing, so emitters' buffers do not belong in a per-draw stats value; `GPUEmitter3D.ByteSize` reports them.

## Testing

`TestGPUEmitter3DSortsBackToFront` runs world and rotated local emitters with 100 slots (padded to 128) on the software renderer and checks live particles come first with non-increasing depth, in the same order and positions as `Emitter3D.SortByDepth` plus `AppendInstances`; `TestGPUEmitter3DAdditiveKeepsSlotOrder` checks additive emitters still pack in slot order. `TestGPUSortStagesCoverEveryPowerOfTwo` checks the padded size and stage count from 1 to 100 slots, and `TestGPUSortRefusesWorkgroupsOverTheLimit` the dispatch-limit refusal and the capacity each refusal suggests. The existing parity tests now run sorted, as their definitions default to alpha. `TestParticleStatsCountsBothSimulators` (`pkg/render3d`) checks counts, draws, `Add` and `Summary` with one GPU emitter and one CPU fallback, and the MCP perf test checks the two JSON fields.

## Consequences

- Alpha-blended GPU effects draw in the same order as on the CPU fallback, at the cost of the sort's dispatches each frame; GPU time for them is not measured yet, as no test runs on a real GPU.
- Remaining under #1639: compaction with indirect draw once NSGo has it, and before/after screenshots on a real GPU.
