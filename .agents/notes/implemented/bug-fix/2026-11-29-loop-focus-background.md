# Agent Note: Pause and release input on lifecycle loss

Status: implemented

## Problem

`game.Loop` stopped updates only in `LifecycleBackground`, so a visible but inactive desktop window or mobile interruption kept simulating. Input watchers also retained held actions until the platform delivered a matching release, and each game implemented different lifecycle effects for pausing and saving.

A loop stopped explicitly before its scope was disposed could still call its quit hook and save state from a previous run.

## Decision

`Loop` exposes `PauseOnLeave` with `LeaveNone`, `LeaveBackground`, and `LeaveInactive`. A matching transition calls `OnLeave` once and sets `Paused`; returning to active leaves the pause set until `SetPaused(false)`. A live run calls `OnLeave` during scope quit unless it already handled backgrounding. An explicitly stopped run leaves its scope-owned hook inert. The exported `Loop.HandleLeave` applies the same policy for a caller that tracks lifecycle itself, and the run calls it untracked so the callbacks' signal reads do not subscribe the lifecycle effect. `Actions.WatchLifecycle` observes the scope lifecycle and calls `Reset` (untracked) whenever it is inactive or backgrounded.

`shmup2d` and `rhythm` wire their game-owned pause functions to `Loop.OnLeave` rather than setting `PauseOnLeave`, keeping their pause menus, music clocks/audio, and Resume buttons synchronized while pausing on both focus loss and backgrounding. `visualnovel`, `idle`, and `rpg2d` wire their save callbacks to `Loop.OnLeave`, so leaving the front and quitting share one save path (with `idle` keeping a separate background watcher only to credit offline progress on return). All gameplay templates, `cryptquest`, `starburst`, and `tutorial/ch09-ship` call `Actions.WatchLifecycle` directly.

## Alternatives considered

- Keep lifecycle handling in each game: rejected because copied effects differed between inactive and background states and left held input stuck.
- Resume automatically on return: rejected because returning to gameplay without the pause menu can advance state before the player is ready.
- Give every run a separate quit-handler scope. This would remove the callback immediately on stop, but would introduce a second scope lifecycle just for a hook that can use the existing run state.
- Use `Loop.PauseOnLeave` directly in `shmup2d` and `rhythm`: rejected because both templates run their title/menu scenes on the same loop and lift gameplay pause through game-owned Resume handlers that also control audio/clocks, so `OnLeave` calling `setPaused(true)` / `pause()` avoids a sticky loop pause that Resume would never clear.

## Consequences

The zero-value loop keeps the previous background-only behavior, while templates that need interruption safety opt into `PauseOnLeave` or `OnLeave`. Save and pause callbacks share one untracked lifecycle and quit hook in `Loop.OnLeave`, and input watchers release all transient state in one place. A game must explicitly unpause after returning to the foreground.

## Verification

`TestPauseOnLeaveFiresOnPauseOnceAcrossInactiveAndBackground` and `TestOnLeaveAtQuitOnlyRunsForLiveLoop` drive real NSGo lifecycle state and host shutdown hooks across active, inactive, and background transitions.

`TestLifecycleLossPausesTheRun` (`shmup2d`) and `TestLosingTheFocusPauses` (`rhythm`) check that both inactive and background transitions pause the run, stay paused on return, and resume on the player's action.

`TestReadLinesPersistAcrossLoadsAndReloads` (`visualnovel`), `TestFocusLossSavesProgress` (`idle`), and `TestWatchLifecycleReleasesHeldKeysWhenTheAppLeavesActive` (`pkg/input`) verify focus-loss saving and input release across inactive and background transitions.
