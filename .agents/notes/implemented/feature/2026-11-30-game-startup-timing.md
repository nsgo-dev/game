# Agent Note: Startup timings in development builds

Status: implemented

## Problem

Frame statistics describe steady-state behavior. They cannot say how long startup took before the loop first advanced, submitted a draw, finished its first asset group, or reached playable input. Regressions in those stages therefore require separate instrumentation from each game.

## Decision

One process-wide recorder starts at Go package initialization. On the web (`js && wasm`), it reads `performance.timeOrigin` and `performance.now()` so `GoInit`, `FirstUpdate`, `FirstDraw`, and `Playable` all share the browser's navigation start (including `.wasm` download and compilation) and emit `nsgo:*` browser performance marks. On native targets, milestones are measured from Go package initialization.

`Loop.Run` records the first completed update and draw callbacks, `assets.Group` records its load duration (`Group.LoadDuration()` and `GroupStats.LoadDuration`) and reports the first completed group to the startup recorder, and the game calls `gamedebug.MarkPlayable` when play becomes available. The milestones are independent because a draw may precede a fixed-step update and `MarkPlayable` may precede the first draw. An explicit recorded flag distinguishes a zero elapsed duration from a pending milestone. Once both the first draw and playable milestones are recorded, the recorder writes one `game startup: ...` summary line through Go's standard logger.

The recorder lives in `internal/startuptime`, which the root loop, `pkg/assets`, and `gamedebug` import. The overlay and `game_perf_readout` display the same timings. A release build compiles the recorder to no-ops while keeping `assets.Group.LoadDuration()` available.

The [load funnel](2026-11-29-load-funnel.md) records download and compile milestones for consent-gated analytics. Startup timings remain local development telemetry, paired with [web startup budget enforcement](../testing/2026-12-01-web-startup-budget.md) for release builds in CI.

## Alternatives considered

- Record timings only in `gamedebug.Overlay.WrapLoop`. This would leave the root loop untouched but require adding an overlay or calling `WrapLoop` before any game can measure its startup. The recorder has release stubs and no diagnostics dependency in the root loop.
- Require the milestones to arrive in update, draw, playable order. This would simplify a progressive display, but fixed-step demand and the host schedule can legitimately draw before the first update or mark playable during root view construction.
- Gate web navigation timing on a new NSGo core API instead of `syscall/js`. `internal/webmcpbridge` and online packages already isolate `syscall/js` behind `js && wasm` build tags; keeping the read inside `internal/startuptime/origin_js.go` avoids waiting on an upstream NSGo API while keeping zero `syscall/js` imports in public game code or release builds.

## Consequences

First occurrences remain available as windows open or the game loop restarts. Every recorded mark allocates one timestamp, while later callbacks take the fast path. Development builds emit at most one startup log line per process once both first draw and playable are recorded, avoiding log noise in partial unit tests. Browser presentation and release-build startup budgets are measured externally by `tools/startupcheck` in CI; Android emulator measurements remain behind issue #1306.

## Verification

The startup recorder tests use an injected clock, navigation offsets, reversed update/draw/playable order, and negative-duration clamping. `pkg/assets` tests `Group.LoadDuration()`, `GroupStats.LoadDuration`, and first-group reporting with a controlled clock. The loop integration test drives NSGo display frames, the performance readout test checks the overlay and MCP values, and the release build test checks that timings remain empty.
