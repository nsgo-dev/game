# Agent Note: RPG2D save slot protection

Status: implemented

## Problem

RPG2D wrote a manual slot or autosave without checking whether the current build could read the existing contents. A save from a newer build or an unreadable slot could therefore be replaced by a new game state, removing the only copy that a compatible build could recover.

## Decision

RPG2D checks a slot with the current `save.Store` before every write. Missing slots are writable. Slots that return a future-version, missing-migration, corrupt, tampered, or other read error are recorded as blocked for the session and remain byte-for-byte untouched. The save menu and checkpoint path report a player-facing reason in a save notice that keeps the package error under Details ([RPG2D save notices and startup error screen](../feature/2026-12-03-rpg2d-save-notices-startup-screen.md)). A successful write clears the slot's blocked state.

## Alternatives considered

- Allowing `save.Store.Save` to decide whether a replacement is safe would preserve ordinary write behavior, but it cannot know that the game has already rejected a slot's payload and would still replace a future-version save.
- Blocking all writes after any slot error would protect data, but would unnecessarily prevent saving to independent empty or readable slots. The state is tracked per slot instead.

## Consequences

Manual saves and autosaves keep unreadable or newer slot contents available for recovery. The game retains a short stable message instead of exposing raw storage details in its headline. A slot remains blocked until a successful write or a new game session, so repairing storage requires retrying from a compatible build or clearing the slot outside the game.

Focused headless tests exercise both a malformed manual slot and a future-version manual slot, and the existing future-version autosave test covers checkpoint writes.
