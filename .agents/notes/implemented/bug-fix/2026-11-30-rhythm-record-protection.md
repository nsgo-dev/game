# Agent Note: Pulse Lanes protects unreadable records

Status: implemented

## Problem

Pulse Lanes opens with an empty record map after a failed read. The first best clear used to save that map over the original slot, replacing a newer build's records or the remaining unreadable copies. A menu-only sentence described all failures as unsuccessful writes.

## Decision

The [rhythm template](../feature/2026-11-25-template-rhythm.md) treats an unsuccessful startup load as read-only for that slot for the session. `ErrNotFound` is a first launch, and any successful load from a backup permits writes. The session still shows new records earned in memory.

The menu and results show [save diagnostics](../feature/2026-11-29-save-diagnostics-1570.md) in player-facing English or Chinese, with raw error, slot, game version and build in copyable details. A typed NSGo quota error supplies the storage-full guidance through the existing pin. A write retry runs the same save path as an improved clear and writes the current map of best scores and combos. Keyboard activation of a notice button clears the pending chart-confirm action so a focused button can open or copy details without starting a chart.

## Alternatives considered

- Display a notice over the active chart. That keeps the warning visible all the time. The chart and calibration use the playfield for timed input, so the menu and results are safer places for actions that change layout or focus.
- Allow writing whenever a newer-version error is absent. This would let players keep new clears after an unreadable save, at the cost of overwriting copies that could still be recovered outside the game.

## Consequences

Players see why records are temporary before playing and on their results. A failed write can be retried without replaying a chart. The pinned store returns success for a restored backup and does not identify it to the template. Until the pin changes, the menu resumes normally after such a recovery.

The generated project drives chart clears through `nsgotest`, checks the original primary and backup bytes, and fills storage to verify that retry writes both new records once space is freed.
