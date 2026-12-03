# Agent Note: RPG2D save notices and startup error screen

Status: implemented

## Problem

RPG2D told the player about a failed save or load with a timed HUD message, and for any failure the protected-slot wording did not cover it printed `Could not save slot 1: ` followed by the raw Go error, with storage keys and package prefixes. A load that fell back to the slot's backup said nothing, so a player who lost recent progress had no explanation. When its data files did not load, the window showed only `err.Error()` on an empty screen, with no version or build for a support report and no way to try again. Issue #1570 asks every template that saves to classify these failures with `save.DiagnosticError` and keep raw errors out of the headline.

## Decision

`template/rpg2d/template/notice.go` owns both screens and their text, which `strings/en.yaml` and `strings/zh.yaml` hold and `l10n.TemplateLocale` picks by the device language.

- `failureNotice` classifies an error from saving to or loading a slot into a `saveNotice` kind: `full` (`storage_full`), `newer` (`future_version`, `missing_migration`), `damaged` (`corrupt`, `tampered`), and `saveFailed` or `loadFailed` for anything else. `loadFrom` uses `Store.LoadInfo` and adds a `backup` notice when `LoadResult.FromBackup` is true.
- `Game.notice` is a comparable value on the rules side, so tests read it without an app. `Game.notify` replaces it; the app mirrors it into a signal in `draw`, and the checkpoint report, which the quit guard and the quit question's **Save and quit** both call, also sets the signal directly, because the quit question pauses the loop whose `draw` would otherwise publish it. A save that succeeds clears a `full` or `saveFailed` notice; every other notice stays until the player presses OK, since the slot it names is still damaged, newer or restored.
- The notice's headline names the slot and the class, a second line gives the next step, and **Details** shows the version and build from `core.App()` (falling back to `game.yaml`'s version outside a packaged build), the slot and the raw error, with **Copy details**. Its buttons take keyboard focus, unlike the menu entries, and reset the input actions on a keyboard press because Enter and Space also confirm in the game.
- `Root` builds the game through `startOrExplain`, a `core.Dynamic` that calls `start` untracked and shows `startupErrorNode` when it fails. Retry bumps a signal the `Dynamic` reads, which disposes the error screen and calls `start` again. A development build opens Details at once, keeping the old behavior of showing a data file's error to a designer editing it under `go tool nsgo dev`.

## Alternatives considered

- Keeping the HUD message and only rewording it per class: the smallest change, but the message disappears after 2.5 seconds, has no room for details or a copy button, and is hidden during battles.
- Retrying save failures from the notice, as cards2d does: rpg2d's saves are explicit menu actions on one of three slots, so saving again from the menu, or into another slot, already is the retry; a second path would have to remember which slot and which progress to write.
- A shared notice package under `pkg/` used by every template: templates are copied into games, not imported, and the issue asks for one small `notice.go` per template so a game's author edits the wording and layout in place.

## Consequences

- RPG2D's player-visible save failures never show a raw error outside Details, and a backup recovery is explained. Its other HUD messages, such as `Saved to slot 1.` and the scene loader's `Could not load area`, are still English literals until the template gets its full string table (#1572).
- Tests in `notice_test.go` cover a full `nsgotest` storage, a backup recovery, a damaged slot, a newer-version slot in English and Chinese, and the startup screen's details, copy and retry, and a **Save and quit** that fails on a full storage; `quit_test.go` checks the notice kind for protected slots. Screenshots are taken only under `nsgo test -target`.
- The idle, action3d, racing3d, fps3d, rts2d and visualnovel templates, the slidegem example and tutorial chapters 8 and 9 still need the same treatment under #1570.
- Related: [RPG2D save slot protection](../bug-fix/2026-12-01-rpg2d-save-protection.md), [Save diagnostics](2026-11-29-save-diagnostics-1570.md).
