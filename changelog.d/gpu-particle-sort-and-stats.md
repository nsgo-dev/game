### Added

- `game/pkg/particles`: `GPUEmitter3D` sorts alpha-blended and premultiplied particles back to front with a bitonic sort in compute shaders, as `Emitter3D.SortByDepth` does on the CPU, so `simulation: gpu` effects no longer draw unsorted; `Simulate` takes the camera position and forward axis, and `ValidateGPUConfig3D` names a `maxParticles` whose padded sort exceeds the device's dispatch limit (#1639).
- `game/pkg/render3d`: `RenderStats.Particles` and `RenderStats.GPUParticles` count live 3D particles and those simulated in compute shaders, filled by `ParticleStats(emitters...)` along with the emitters' draws, triangles and vertices, shown by `Summary` and reported by the MCP perf readout as `particles` and `gpu_particles` (#1639).
