# Agent Note: Pause and release input on lifecycle loss

Status: implemented

## Problem

`game.Loop` stopped updates only in `LifecycleBackground`, so a visible but inactive desktop window or mobile interruption kept simulating. Input watchers also retained held actions until the platform delivered a matching release, and each game implemented different lifecycle effects for pausing and saving.

A loop stopped explicitly before its scope was disposed could still call its quit hook and save state from a previous run.

## Decision

`Loop` exposes `PauseOnLeave` with `LeaveNone`, `LeaveBackground`, and `LeaveInactive`. A matching transition calls `OnLeave` once and sets `Paused`; returning to active leaves the pause set until `SetPaused(false)`. A live run calls `OnLeave` during scope quit unless it already handled backgrounding. An explicitly stopped run leaves its scope-owned hook inert. The exported `Loop.HandleLeave` applies the same policy for a caller that tracks lifecycle itself, and the run calls it untracked so the callbacks' signal reads do not subscribe the lifecycle effect. `Actions.WatchLifecycle` observes the scope lifecycle and calls `Reset` whenever it is inactive or backgrounded.

`shmup2d` uses its game-owned pause on focus loss and backgrounding. This keeps its existing menu, input reset and music pause together, and the menu's Resume action lifts the same pause.

The other templates and tutorial chapter that bind gameplay actions call `Actions.WatchLifecycle` directly. Their save and pause effects remain focused on their existing background behavior, while held input is released on both inactive and background transitions.

## Alternatives considered

- Keep lifecycle handling in each game: rejected because copied effects differed between inactive and background states and left held input stuck.
- Resume automatically on return: rejected because returning to gameplay without the pause menu can advance state before the player is ready.
- Give every run a separate quit-handler scope. This would remove the callback immediately on stop, but would introduce a second scope lifecycle just for a hook that can use the existing run state.
- Use the shared sticky loop pause for `shmup2d`. The template still pins a published game module without the loop policy. The game-owned pause also already connects the menu, input and audio to Resume.

## Consequences

The zero-value loop keeps the previous background-only behavior, while templates that need interruption safety opt into `PauseOnLeave`. Existing save callbacks can move to `OnLeave`, and input watchers release all transient state in one place. A game must explicitly unpause after returning to the foreground.

## Verification

`TestOnLeaveAtQuitOnlyRunsForLiveLoop` drives real NSGo lifecycle state and runs the host's shutdown hooks. It checks active, inactive, and background quit ordering with a stopped run and its replacement sharing the same scope.

`TestLifecycleLossPausesTheRun` checks that `shmup2d` shows the pause menu, stops stepping while inactive or backgrounded, stays paused on return, and resumes on the player's action.

The template and tutorial source checks cover lifecycle watcher registration alongside their existing playthrough and pause tests.
