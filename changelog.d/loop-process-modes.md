### Added

- `game`: `Loop.PausedUpdate` and `Loop.RealUpdate` run fixed-step updates at `Rate` on unscaled display time while paused or regardless of pause and `TimeScale`, leaving `Loop.Steps` and `Loop.Elapsed` unaffected (#1360).
- `game/entities`: `ProcessMode` (`ProcessPausable`, `ProcessWhenPaused`, `ProcessAlways`), `Mode`, `Scheduler.StepPaused`, `Scheduler.SetEnabled`, and `Scheduler.Enabled` control which systems run while paused or switched off without changing resolved order or allocating (#1360).
- `game/flow`: `Clock` (`ClockGame`, `ClockReal`), `Timers.AfterOn`, `Timers.EveryOn`, `Timers.UpdateReal`, and `Timer.Clock` let UI and hit-stop timers count real display time independently of `Timers.Paused` and `Loop.TimeScale` (#1360).
- `examples/hitstop`: live arena example demonstrating hit-stop impact freeze, `ProcessAlways` camera shake, `ProcessWhenPaused` animated pause overlay over the live scene, slow-motion clock divergence, and `Scheduler.SetEnabled` (#1360).
