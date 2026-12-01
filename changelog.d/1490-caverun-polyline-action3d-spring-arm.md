### Added

- `examples/caverun`: the first lava pit has a hidden Tiled polyline ramp, collided through `tilemap.ObjectLayer.PhysicsBodies`, with a test that a body rests on it.

### Fixed

- `template/action3d`: the orbit camera sweeps a `physics3d` sphere along its arm instead of casting a ray, so a wall corner no longer clips the lens.
