# Agent Note: Pause and release input on lifecycle loss

Status: implemented

## Problem

`game.Loop` stopped updates only in `LifecycleBackground`, so a visible but inactive desktop window or mobile interruption kept simulating. Input watchers also retained held actions until the platform delivered a matching release, and each game implemented different lifecycle effects for pausing and saving.

## Decision

`Loop` exposes `PauseOnLeave` with `LeaveNone`, `LeaveBackground`, and `LeaveInactive`. A matching transition calls `OnLeave` once and sets `Paused`; returning to active leaves the pause set until `SetPaused(false)`. `OnLeave` also runs once during scope quit when it has not already run for the current leave. The exported `Loop.HandleLeave` applies the same policy for a caller that tracks lifecycle itself, and the run calls it untracked so the callbacks' signal reads do not subscribe the lifecycle effect. `Actions.WatchLifecycle` observes the scope lifecycle and calls `Reset` whenever it is inactive or backgrounded.

## Alternatives considered

- Keep lifecycle handling in each game: rejected because copied effects differed between inactive and background states and left held input stuck.
- Resume automatically on return: rejected because returning to gameplay without the pause menu can advance state before the player is ready.

## Consequences

The zero-value loop keeps the previous background-only behavior, while templates that need interruption safety opt into `PauseOnLeave`. Existing save callbacks can move to `OnLeave`, and input watchers release all transient state in one place. A game must explicitly unpause after returning to the foreground.
