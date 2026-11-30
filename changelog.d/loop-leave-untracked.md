### Fixed

- `game.Loop`: `OnLeave` and the `OnPause` that `PauseOnLeave` triggers run untracked, so a signal they read no longer reruns the loop's lifecycle effect and calls `OnLeave` again, pausing and saving a second time, while the app stays inactive.
