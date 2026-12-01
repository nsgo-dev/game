### Added

- `game bench -against <dir>` runs the benchmarks of another checkout, usually the commit a change is based on, interleaved with the change's own on the same machine, and holds ns/op to their times instead of the stored ones, on any processor; B/op and allocs/op are still held to the stored baseline. A benchmark whose stored ns/op the change raises or lowers is held to the reference's time scaled by the same ratio. `tooling/bench` adds `Reference` and `EvaluateAgainst` for it.

### Fixed

- The Performance baselines check no longer fails on `BenchmarkLoadAtlas` and other benchmarks when CI lands on a slower machine of the same processor model: it compares each change with the commit it is based on, measured on the same machine.
- `game bench` retries an ns/op-only regression whenever B/op and allocs/op are within their limits; it used to skip the retry unless both equalled the stored values exactly.
