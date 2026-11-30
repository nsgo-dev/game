### Fixed

- `physics`: `MoveOptions.FloorSnapLength` snaps from where the step ends and against `UpX`/`UpY`, only for a body that was grounded and is not moving up, so jumps and ledges are no longer pulled back to the floor (#1378).
- `spawn`: `Director.Step` keeps `maxLive` across steps, spawns a whole group that has no `interval`, places spawns outside an off-center view, and `Parse` refuses NaN and infinite times and trailing documents with `*loaderr.Error` paths (#1516).
- `progression`: level-pack load errors are `*loaderr.Error` values naming the field (#1524).

### Removed

- `random`: the package-level `SampleWeighted` function, a duplicate of `Stream.SampleWeighted` (#1517).
- `physics`: `MoveOptions.FloorStopOnSlope` and `FloorConstantSpeed`, which had no effect (#1378).
- `sound`: `EQ`, a duplicate of `Gain` in decibels, and the `compressor`, `limiter` and `eq` bus-layout fields, which no bus layout could load (#1399).
