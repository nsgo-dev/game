# Agent Note: Debug overlay loop controls

Status: implemented

## Problem

The overlay measured a wrapped loop but exposed no shared control methods for
pause, single-step, or slow motion, even though `game.Loop` already supports all
three operations.

## Decision

`gamedebug.Overlay` retains its wrapped loop and exposes `SetPaused`, `Step`, and
`SetTimeScale`. Methods delegate to `game.Loop`, and release builds provide
zero-cost no-op stubs.

## Alternatives considered

- Duplicating loop state inside the overlay was rejected because it can diverge
  from the loop's actual pause and timing state.
- Adding platform key handlers in the package was rejected because key bindings
  and touch UI belong to each game's view.

## Consequences

Examples and templates can add controls without reaching into loop internals. The default key bindings, panel buttons, console commands and template wiring that remained follow-up work here are implemented in [Debug overlay pause, step and time-scale controls](2026-12-01-debug-overlay-controls-1498.md).
