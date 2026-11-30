### Added

- `game/spawn`: an optional `maxPerStep` in the spawn document spreads a refill held back by `maxLive` over several steps instead of releasing it in one frame, `Director.SkipDue` drops spawns that came due while the game did not want them, and `Director.AppendStep` reuses a buffer so stepping allocates nothing (#2638).
