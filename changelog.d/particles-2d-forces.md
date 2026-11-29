### Added

- `particles`: 2D emitters take `dampingMin`/`dampingMax`, `radialAccelMin`/`radialAccelMax` and `tangentialAccelMin`/`tangentialAccelMax` ranges, from which each particle picks its damping and its radial and tangential acceleration at spawn from the emitter's seed; radial and tangential forces act around `X`, `Y` in world space and the local origin in local space (#1376).
