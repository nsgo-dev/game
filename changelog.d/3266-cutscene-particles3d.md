### Added

- `pkg/cutscene`: a timeline control clip can play a version 1 3D particle definition with `particles3d`, placed at its `target`'s world transform plus a local-space `offset: [x, y, z]`; the emitter is replayed on the CPU so `Seek` is deterministic, `TimelineTarget.LoadParticles3D` loads the definition, `TimelineTarget.OnControlParticles3D` reports its lifecycle and `TimelinePlayer.ActiveParticleEmitters3D` returns the active emitters, including those of nested cutscenes (#3266).
- `pkg/tooling`: `game check` reports a missing or malformed `particles3d` definition, and `game mv` and `game index` track `particles3d` paths in cutscenes (#3266).
