# Agent Note: controller lifecycle callbacks

Status: implemented

## Problem

Games using `input.Actions` could observe held input being released when a controller disappeared, but had no lifecycle signal to pause and ask the player to reconnect.

## Decision

`Actions` tracks seen controller IDs and invokes `OnControllerLost` when a known ID disappears from a snapshot, then `OnControllerRestored` when that ID returns. Callbacks run on the input goroutine while the snapshot is applied.

## Alternatives considered

Requiring every game to diff `Gamepads()` duplicates lifecycle logic and misses transitions between loop steps. Reusing `Players` would force single-player games to restructure their input ownership. The callbacks preserve the existing `Actions` API and let each game choose its pause and prompt policy.

## Consequences

Single-player games can add reconnect UI without changing their input architecture. The optional [single-player pause policy](2026-11-30-action-controller-loss-policy.md) adds active-device and recovery tracking. Games control their own prompt presentation.
