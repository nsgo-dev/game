### Changed

- `game/save`: `QuitGuard` is the one close and quit policy for unsaved progress. Its new `CanSave` callback makes an ordinary unsaved request return the new `QuitSave` (save, then close; ask if the save fails) instead of `QuitAsk`, and a forced request with nothing unsaved or no `Save` returns `QuitAllow` (#1574).

### Deprecated

- `game/save`: `DirtyState`, `CloseDecision` and its `CloseAllow`, `ClosePrompt` and `CloseSave` constants, in favor of `QuitGuard` with `CanSave`, which returns `QuitAllow`, `QuitAsk` and `QuitSave` for the same cases and also handles forced shutdown (#1574).
