### Added

- `pkg/idle`: add wall-clock `Jobs` (`Start`, `Remaining`, `SpeedUp`, `Cancel`, `Collect` in finish order), versioned JSON/YAML saved forms (`MeterState`, `JobsState`) with `Seen` high-water rewind protection, optional `TimeSource`/`TimeFunc` and `SyncedClock` for trusted server time, and wire `idle.Meter` bellows charges into the `idle` template (#1518).
