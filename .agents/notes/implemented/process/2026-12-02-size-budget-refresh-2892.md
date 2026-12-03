# Agent Note: Refresh mobile and WebAssembly size budgets for merge tooling

Status: implemented

## Problem

The merge-driver completion change increases the native and WebAssembly artifacts used by the size checks. The existing budgets were based on earlier baselines and rejected the current artifacts even though the size growth is intentional and measurable.

## Decision

Refresh the Cave Run Android and WebAssembly budgets and the generic Android and WebAssembly sizeprobe budgets from the artifacts measured by the CI run for this change. Each measured raw, gzip, archive, and native-library value receives five percent headroom, preserving the repository's existing budget policy.

## Alternatives considered

- Raise only the failing values by the observed delta: rejected because it would remove the documented five-percent headroom policy.
- Skip the size checks for this change: rejected because future regressions must remain visible.

## Consequences

The current artifacts pass their size checks while retaining five-percent growth headroom. The refreshed notes state the new measured baselines so a future intentional size change can repeat the same calculation.
