# Agent Note: One quit decision for unsaved progress

Status: implemented

## Problem

Two parallel changes for #1574 each added a close policy to `pkg/save`. `QuitGuard` (`Unsaved`, `Save`, `Decide(forced)`, `SaveForced`) returned `QuitAllow`, `QuitAsk` or `QuitSaveAndAllow` and always asked on an ordinary unsaved quit. `DirtyState` (`Dirty`, `Decide(saveAvailable)`) returned `CloseAllow`, `ClosePrompt` or `CloseSave` and saved silently whenever a save was available, but knew nothing of forced shutdown. A template had two answers to the same question, and they disagreed on whether an unsaved quit saves or asks.

Window close, Cmd+Q and Alt+F4 can wait for a dialog; a system shutdown or the OS terminating a backgrounded app cannot. Some games can save at any moment, some only outside battles or cutscenes, and some never save on quit because quitting may mean abandoning a run.

## Decision

`save.QuitGuard` (`pkg/save/quitguard.go`) is the one close and quit policy; `DirtyState` and `CloseDecision` (`pkg/save/dirty.go`) are deprecated in its favor. It has three optional callbacks: `Unsaved` (progress a quit would lose), `CanSave` (an ordinary request may save now without asking) and `Save` (writes the progress). `Decide(forced)` returns:

- `QuitAllow` when nothing is unsaved, or for a forced request without `Save`.
- `QuitSaveAndAllow` for a forced request with `Save`: the caller calls `SaveForced` and closes even when it fails, because the platform will not wait and a failing save must not trap the player in a quit loop.
- `QuitSave` for an ordinary request when `Save` is set and `CanSave` reports true: the caller saves and closes, and asks as for `QuitAsk` when the save fails, so a failed save never loses progress silently.
- `QuitAsk` for any other ordinary unsaved request.

`CanSave` defaults to never, so a guard without it keeps the ask-first behavior the original `QuitGuard` had, and saving silently is an opt-in per game. `CanSave` does not gate forced requests: there is no player to ask, so a best-effort save is the only way to keep the progress, and `Save` itself may refuse a state it cannot write.

The type started in the root package and moved to `pkg/save` when the root was narrowed to the Loop. `pkg/save` is a stable package, so `DirtyState` keeps working unchanged under a `Deprecated:` doc comment and follows the deprecation steps in `docs/en/stability.md`: removed in v0.6.0 at the earliest. `TestQuitGuardCoversDirtyState` checks that the replacement its deprecation names decides every case the same way.

## Alternatives considered

- Keep `DirtyState` and drop `QuitGuard`. Its plain `Dirty` field and `saveAvailable` argument are the simplest API, but it has no forced-shutdown outcome and no place for the save itself, so every adapter would rebuild the best-effort path.
- Remove `DirtyState` outright, since no tag contains it. Rejected because `pkg/save` is stable and the Exported API compatibility check compares against the pull request base, not the last tag, so the removal fails CI; deprecation costs one small file until v0.6.0.
- Keep both types and document which to use. Each is small, but templates would still pick between two policies that disagree on an unsaved quit.
- Always ask on an ordinary unsaved quit (the original `QuitGuard`). Safe, but a game that can save at a checkpoint would show a dialog it does not need.
- Always save on quit. Rejected because some games intentionally discard a run and because save failures must not trap the player.
- Treat forced shutdown like an ordinary dialog. Rejected because the platform may terminate the process before a response.

## Consequences

Desktop, mobile lifecycle and template adapters share one deterministic policy and test it without platform bindings (`pkg/save/quitguard_test.go` covers every combination of the callbacks and `forced`). A forced request with nothing unsaved now returns `QuitAllow` instead of `QuitSaveAndAllow`, so the adapter skips a pointless save. The [desktop adapter](../feature/2026-11-30-gameui-quit-adapter.md) uses this policy to run the game’s confirmation. Concrete dialogs and template state remain follow-up work.
