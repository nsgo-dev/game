# Agent Note: Fur base mesh validation

Status: implemented

## Problem

`GenerateFurMesh` indexed authored base geometry while sampling strands. Malformed indices could panic, and an unbounded strand count could trigger an avoidable oversized allocation.

## Decision

Validate base positions and triangle indices before sampling, and enforce the scene format's 200,000 strand limit in the public generator. Keep the point-base case supported for existing CPU-only generation tests.

## Consequences

Malformed input returns an error instead of panicking, while valid generation remains deterministic. The direct helper now matches the documented count bound even when callers bypass scene validation.
