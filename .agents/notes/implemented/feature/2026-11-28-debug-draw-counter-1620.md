# Agent Note: sprite draw counter

Status: implemented

## Problem

Sprite batching costs were invisible unless each game maintained its own counters.

## Decision

Add an optional `sprite.DrawCounter` attached to `Batch.Stats`. It records atlas submissions, the sprites in those submissions, single-sprite submissions and break reasons, and can be reset per frame. Nil leaves rendering unchanged.

## Consequences

Debug integrations can report draw submission totals and sprite-level break reasons without changing gameplay code. Tilemap, particles, overlay/MCP wiring and higher-level aggregation remain follow-up work.

## Alternatives considered

Always-on counters were rejected because release builds and steady-state rendering should not pay for diagnostics. Requiring a game-owned callback was rejected because it recreates the missing accounting burden.
