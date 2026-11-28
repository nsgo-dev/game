# Agent Note: Server load-shedding boundary

Status: implemented

## Problem

Gameserver already reports tick overruns and room inbox pressure, but documentation did not state how those signals relate to future room admission and readiness behavior.

## Decision

Document admission caps and busy readiness as a policy layer above per-room inbox limits. Existing Runner and health callbacks remain unchanged until a shared capacity API can coordinate rooms, overruns, hysteresis and handshake refusal.

## Alternatives considered

Treating inbox limits as process-wide load shedding would confuse packet backpressure with match CPU capacity. Automatically refusing rooms from an overrun callback without hysteresis would flap readiness and make behavior nondeterministic.

## Consequences

Operators have an explicit boundary for adding capacity policy without changing current room behavior. A future implementation must preserve existing overruns and health contracts while adding fake-clock tests for hysteresis.

## Verification

The bilingual gameserver docs, changelog and note validation pass. Existing gameserver tests cover Runner overruns, room limits and health behavior.
