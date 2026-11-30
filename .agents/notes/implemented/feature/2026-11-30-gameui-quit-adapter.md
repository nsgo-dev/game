# Agent Note: Guarding desktop game quit and window close

Status: implemented

## Problem

A [quit decision](../architecture/2026-11-30-save-quit-decision.md) describes what to do about unsaved progress. Games still need platform callbacks to honor the decision. In the pinned NSGo version, macOS can close the last window without an application quit request. [nsgo-dev/nsgo#2697](https://github.com/nsgo-dev/nsgo/issues/2697)

## Decision

`gameui.GuardQuit` connects `save.QuitGuard` to application quit requests and the scope's window close events. Application quit can defer its existing answer. A window close cancels the native request and the adapter posts a programmatic close if the player confirms. Both routes share one pending confirmation so overlapping close and quit events cannot show duplicate dialogs. The adapter cancels the deferred answer when its scope ends.

The game supplies its confirmation view and optional pause callback on the owning scope. A forced quit makes a best-effort save and proceeds. An ordinary automatic save that fails reports the error and asks before closing.

`QuitConfirmation` supplies the alert dialog. Cancel receives initial focus, and Escape and controller Back cancel the request. The optional save action leaves the dialog open and announces a failed save so the player can retry. The game controls when saving is available and can reuse the view and customize its copy for restarting or leaving a match.

## Alternatives considered

Only register the platform's application quit callback. That is shorter, but it misses the window close button on macOS. Registering both handlers lets them share the same guard and pending state.

Make the guard set the engine loop's pause flag directly. That makes simple examples shorter. Menus and lifecycle state also pause games, so an optional callback lets each game combine those conditions and avoid resuming an unrelated pause.

Build on `ui.AlertDialog` to get default actions in a smaller declaration. It dismisses after any action. `ui.Dialog` supports the same alert role and lets the save button retain focus for a retry after a write fails.

## Consequences

Games use one adapter in the window scope and supply the confirmation and simulation pause appropriate to their UI. An ordinary unsaved request stays canceled until the game supplies an answer.

Hollowbrook compares its serializable progress with the last successful save or load. This covers changes from inventory, quests, dialogue and combat without making each mutator maintain a dirty flag. The separately loadable checkpoint saves at resumable points and keeps the manual slots available. Mid-battle and mid-conversation saves require a format that can restore those modes.

The RTS and FPS templates pause their loops while asking and preserve each game's pause menu state. The templates enable native controller focus navigation only while the quit dialog is open and reset held input at both transitions so the answer does not also act on the game.

## Verification

The headless Mac window tests cover an unsaved application quit, duplicate window close, cancel, forced save failure, a clean quit, and a confirmed window close. The dialog tests exercise keyboard Cancel and Quit, controller Back and Save and quit, and retry after a save failure.

The template tests exercise the RPG manual save baseline and separate background checkpoint, the RTS close button during a match and the FPS application quit request. Each template is tested from a standalone module rendered with its declared module requirements.
