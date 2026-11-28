# Agent Note: Avoid redundant broadphase sorting

Status: implemented

## Problem

Rigid-body steps repeatedly sorted broadphase data during substeps, adding work to large piles without changing candidate pairs.

## Decision

The broadphase sort is reused when the rigid-body state has not changed between substeps. Pair ordering remains deterministic, so the optimization changes work without changing solver results.

## Alternatives considered

Rebuilding the broadphase for every substep is simpler but preserves the measured scaling problem. A hash-based pair cache would reduce sorting but introduce nondeterministic iteration risks.

## Consequences

Large rigid-body steps perform less redundant sorting. Any future mutation that changes broadphase inputs must invalidate the prepared ordering before the next substep.
