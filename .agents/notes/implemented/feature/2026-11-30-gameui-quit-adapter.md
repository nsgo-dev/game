# Agent Note: Guarding desktop game quit and window close

Status: implemented

## Problem

A [quit decision](../architecture/2026-11-30-save-quit-decision.md) describes what to do about unsaved progress. Games still need platform callbacks to honor the decision. On macOS the last window can close without an application quit request.

## Decision

`gameui.GuardQuit` connects `save.QuitGuard` to application quit requests and the scope's window close events. Application quit can defer its existing answer. A window close cancels the native request and the adapter posts a programmatic close if the player confirms. Both routes share one pending confirmation so overlapping close and quit events cannot show duplicate dialogs. The adapter cancels the deferred answer when its scope ends.

The game supplies its confirmation view and optional pause callback on the owning scope. A forced quit makes a best-effort save and proceeds. An ordinary automatic save that fails reports the error and asks before closing.

## Alternatives considered

Only register the platform's application quit callback. That is shorter, but it misses the window close button on macOS. Registering both handlers lets them share the same guard and pending state.

Make the guard set the engine loop's pause flag directly. That makes simple examples shorter. Menus and lifecycle state also pause games, so an optional callback lets each game combine those conditions and avoid resuming an unrelated pause.

## Consequences

Games use one adapter in the window scope and supply the confirmation and simulation pause appropriate to their UI. An ordinary unsaved request stays canceled until the game supplies an answer. The pinned scaffold dependencies predate this adapter, so wiring the templates needs a compatible game module pin.

## Verification

The headless Mac window tests cover an unsaved application quit, duplicate window close, cancel, forced save failure, a clean quit, and a confirmed window close. A separate test verifies fallback to confirmation after an ordinary automatic save fails.
