### Fixed

- `game.Loop` skips the quit save callback after its run has stopped, so an old run cannot save stale state when the app quits (#1703).
- The `shmup2d` template pauses a run when the app loses focus and keeps the pause menu open on return (#1703).
