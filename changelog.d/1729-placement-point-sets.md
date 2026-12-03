### Added

- `game/procgen`: placement files gain named point sets, `poisson` and `shape` samplers, `density` (with seeded noise), `distanceTo` and `subtract` filters, per-step `rotation`, `scale` and `jitter`, and weighted `spawn` lists, with bit-identical points on amd64 and arm64; `PlacementPoint` gains `Rotation` and `Scale`, and a step without a `prefab` or `spawn` list now only feeds later steps (#1729).
