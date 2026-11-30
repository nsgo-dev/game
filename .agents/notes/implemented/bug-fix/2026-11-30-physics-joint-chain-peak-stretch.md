# Agent Note: Guard peak stretch in long joint chains

Status: implemented

## Problem

The existing #1711 regression tests measured only the final chain length after ten seconds. A solver could drift beyond the acceptance budget during a swing and recover before the final sample, leaving a long-chain instability undetected.

## Decision

Measure the chain length after every fixed-step update in the existing 2D and 3D 20-link and 40-link scenarios, including the 100:1 end-mass case. Fail when either the final or peak stretch reaches the scenario budget. The tests exercise the substep solver introduced by #1710 and the long-chain implementation from #1711 without adding a second solver path.

## Alternatives considered

Adding more solver iterations in the tests would hide the runtime default and increase test cost without guarding the shipped settings. Re-running only the final sample leaves the transient regression unobserved.

## Consequences

The acceptance budget is now checked over the complete deterministic trajectory. Snapshot formats and runtime defaults remain unchanged.

## Verification

`go tool nsgo test ./pkg/physics ./pkg/physics3d -- -run TestJointChainsDefaultSettings` passes.
