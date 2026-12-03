### Added

- `game/cutscene`: 3D `move3d` clips key full rotation with `fromRot`/`toRot` (Euler degrees in the scene's `rotX`/`rotY`/`rotZ` convention, slerped) and scale with `fromScale`/`toScale`, seekable like the rest of the clip; a `move3d` clip may now turn or scale an actor in place without `toPos` or `path` (#3086).

### Fixed

- `game/cutscene`: a `move3d` clip no longer wipes a 3D actor's authored pitch and roll; its yaw turns the actor's rotation around +Y instead of replacing it (#3086).
