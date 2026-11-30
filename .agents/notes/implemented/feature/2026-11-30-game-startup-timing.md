# Agent Note: Startup timings in development builds

Status: implemented

## Problem

Frame statistics describe steady-state behavior. They cannot say how long startup took before the loop first advanced, submitted a draw, or reached playable input. Regressions in those stages therefore require separate instrumentation from each game.

## Decision

One process-wide recorder starts at Go package initialization. `Loop.Run` records the first completed update and draw callbacks, and the game calls `gamedebug.MarkPlayable` when play becomes available. The milestones are independent because a draw may precede a fixed-step update. An explicit recorded flag distinguishes a zero elapsed duration from a pending milestone.

The recorder lives in `internal/startuptime`, which the loop and `gamedebug` both import. The overlay and MCP readout display the same timings. A release build compiles the recorder to no-ops.

The [load funnel](2026-11-29-load-funnel.md) records download and compile milestones for consent-gated analytics. Startup timings remain local development telemetry.

## Alternatives considered

- Record timings only in `gamedebug.Overlay.WrapLoop`. This would leave the root loop untouched but require adding an overlay or calling `WrapLoop` before any game can measure its startup. The recorder has release stubs and no diagnostics dependency in the root loop.
- Require the milestones to arrive in update, draw, playable order. This would simplify a progressive display, but fixed-step demand and the host schedule can legitimately draw before the first update.

## Consequences

First occurrences remain available as windows open or the game loop restarts. Every recorded mark allocates one timestamp, while later callbacks take the fast path. The Go timestamp covers the work after the platform starts initializing this package. Browser navigation, presentation, resource timings, Android measurements, and performance budgets need their own timing sources and CI.

## Verification

The startup recorder tests use an injected clock and reversed update/draw order. The loop integration test drives NSGo display frames, the performance readout test checks the overlay and MCP values, and the release build test checks that timings remain empty.
