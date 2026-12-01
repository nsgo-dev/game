# Agent Note: Loop process modes, scheduler pause/enable states, and dual-clock timers

Status: implemented

## Problem

`game.Loop.Paused` and `TimeScale` were all-or-nothing: pausing halted every fixed-rate update, and slow-motion scaled everything together. `entities.Scheduler` had no way to split systems between active and paused steps or toggle a system off without re-registering it, and `flow.Timers` advanced every timer on a single pausable clock. Common action-game patterns — animated pause overlays drawn over a live scene, camera shake during hit-stop freezes, and real-time UI timers during bullet time — forced callers to split updates and timers manually.

## Decision

Introduce coordinated display-time updates, system process modes, per-system enable switches, and dual-clock timers across `game`, `pkg/entities`, and `pkg/flow` without disturbing deterministic gameplay step counts or zero-allocation scheduler hot loops.

### Loop display-time update streams (`loop.go`)

- `Loop.PausedUpdate` runs at `Rate` on unscaled display time while `Paused` is `true`, ignoring `TimeScale` and capped by `MaxSteps`.
- `Loop.RealUpdate` runs at `Rate` on unscaled display time whether or not the loop is paused or scaled, also capped by `MaxSteps`.
- Both share one unscaled display accumulator (`loopRun.realAcc`), reset to `0` when neither callback is active (`!hasPaused && !hasReal`) or when an `OnDemand` + `Idle()` loop sits idle, so pausing never replays a stale backlog.
- Display-time updates run **ahead** of `Update` on each frame:
  - When unpaused (`!wasPaused`), `RealUpdate` runs before `Update`. Pausing from `RealUpdate` immediately prevents `Update` on that frame, and a `ClockReal` hit-stop timer scheduled from `Update` receives its full duration starting on the next frame (avoiding a 1-frame off-by-one truncation where a 1-frame hit-stop would expire on the same frame it began).
  - When paused (`wasPaused`), each display step invokes `PausedUpdate` (while `Paused` stays `true`) and then `RealUpdate`. If either unpauses the loop, `Update` resumes on the following frame with no catch-up backlog.
- `Loop.Steps()`, `Loop.Elapsed()`, and `Loop.ElapsedSeconds()` count only `Update` steps (unpaused scaled steps and explicit `Step`/`StepNow`), never `PausedUpdate` or `RealUpdate`, preserving replay determinism.
- On `OnDemand: true` loops, a frame where `PausedUpdate` or `RealUpdate` executes at least one step triggers `Draw` (`shouldDraw := !r.loop.OnDemand || r.loop.dirty || realSteps > 0`) without resetting `awakeIdle`, so an animated pause overlay still redraws while honoring `PausedAwake` screen-sleep release ([loop paused keep-awake](../bug-fix/2026-11-28-loop-paused-keep-awake.md)).

### Scheduler process modes and toggling (`pkg/entities/scheduler.go`)

- `ProcessMode` defines `ProcessPausable` (zero/default, `Step` only), `ProcessWhenPaused` (`StepPaused` only), and `ProcessAlways` (both `Step` and `StepPaused`), configured via `Mode(m ProcessMode)` on `AddSystem` (rejecting unrecognized values with `ErrInvalidProcessMode`).
- `Scheduler.SetEnabled(name, enabled)` flips an in-place `disabled` flag without marking the schedule dirty or changing `Order()`/`String()`, returning `ErrEmptySystemName` or `ErrUnknownSystem` for invalid names. `Scheduler.Enabled(name)` reports whether a registered system is currently enabled.
- Calling `SetEnabled` inside a running `Step` or `StepPaused` takes effect immediately for later systems in the same step because the loop checks `sys.disabled` right before each system.
- Disabled systems and systems excluded by the current step's mode are skipped before evaluating `RunIf` conditions or advancing `w.changeTick`. Both `Step` and `StepPaused` apply `FlushAfter` and end-of-step `w.ApplyCommands()` with zero steady-state heap allocations.

### Dual-clock timers (`pkg/flow/timer.go`)

- `Clock` defines `ClockGame` (zero/default) and `ClockReal`. `After`/`Every` target `ClockGame`; `AfterOn`/`EveryOn` accept an explicit `Clock`; `Timer.Clock()` reports the handle's clock.
- `Timers.Update(dt)` advances only `ClockGame` timers and respects `Timers.Paused`.
- `Timers.UpdateReal(dt)` advances only `ClockReal` timers and ignores `Timers.Paused`, so wiring `Loop.OnPause = timers.SetPaused` and `Loop.RealUpdate = timers.UpdateReal` keeps hit-stop and UI timers running during pause and slow-motion.
- `Timers.Clear()` cancels timers across both clocks; re-entrant scheduling and cancellation inside callbacks share the existing `depth` / `compact()` safety mechanism.

## Alternatives considered

- **Running `RealUpdate` after `Update` on each frame**: rejected because a hit-stop triggered during `Update` (setting `Paused = true` and scheduling `timers.AfterOn(ClockReal, d, unpause)`) would immediately lose one full step of `d` in the same frame's `RealUpdate`, erasing a 1-frame hit-stop completely. Running display-time updates before `Update` gives scheduled real-clock timers their exact requested duration and lets `RealUpdate` pause the loop before `Update` runs.
- **Separate `Scheduler` instances for active vs paused systems**: rejected because `ProcessAlways` systems (such as camera shake or HUD sync) would have to be registered twice and could not share `Before`/`After` ordering constraints with `ProcessPausable` and `ProcessWhenPaused` systems. Filtering one topological order in `Step` and `StepPaused` keeps a single deterministic order and zero allocations.
- **Two separate `flow.Timers` structs instead of a `Clock` field**: rejected because callers already wire one `Timers` value per scene (including `Clear()` on scene exit and shared callback mutation); tagging each `Timer` with `Clock` keeps one lifecycle and one API surface while separating `Update` from `UpdateReal`.

## Consequences

- **Benefits**: Action games can combine hit-stop, slow-motion, camera shake, and live pause overlays cleanly (`examples/hitstop`), without hand-splitting accumulators or breaking `Loop.Steps()`/`Elapsed()` determinism, `RunIf` conditions ([entities system conditions](2026-11-28-entities-system-conditions.md)), deferred commands ([entities deferred commands and lifecycle hooks](2026-12-01-entities-commands-hooks-1359.md)), or `OnDemand` idling ([loop on-demand idle](../bug-fix/2026-11-28-loop-ondemand-idle.md)).
- **Costs**: `loopRun` tracks one extra `time.Duration` accumulator (`realAcc`), `systemEntry` adds 2 bytes (`mode`, `disabled`), and `Timer` adds 1 byte (`clock`). Existing code that leaves `PausedUpdate`, `RealUpdate`, `Mode`, and `Clock` at their zero values keeps identical behavior.
