### Added

- `game/pkg/particles`: 3D definitions with `simulation: gpu` step, expire and pack their particles in compute shaders through `GPUEmitter3D`, which emits from the same seeded stream as `Emitter3D` and never reads particle data back; `NewSimulatedEmitter3D` picks it or, on devices without compute, an `Emitter3D` with `fallbackMaxParticles` in place of `maxParticles`, and `ValidateGPUConfig3D` names a `maxParticles` the device cannot hold and the fields only the CPU simulator runs, such as `colliders`, `trail` and `subEmitters` (#1639).
