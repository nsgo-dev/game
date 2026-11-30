### Fixed

- `spawn.Director` gains `SetMaxPerStep`, `SkipDue` and `AppendStep`, so a refilled live cap spreads over several steps instead of releasing its whole due backlog in one frame, and a fixed step that emits spawns allocates nothing.
