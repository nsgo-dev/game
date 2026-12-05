### Added

- `pkg/sceneformat`: version 4 objects and overrides accept a `smokeDomain` block declaring a smoke and fire simulation domain (resolution up to 128 cells per axis, fixed step rate, boundary, buoyancy, vorticity, dissipation, cooling, shading, a fire emission ramp and sources that name other scene objects); it is validated with field paths, cloned, merged, overridden, re-encoded and described by the scene JSON Schema, while simulating and drawing it is still to come (#3272).
