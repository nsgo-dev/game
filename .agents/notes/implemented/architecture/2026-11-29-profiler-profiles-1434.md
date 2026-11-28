# Agent Note: profiler profiles

Status: implemented

## Problem

The profiler exposed counters but no way to capture function-level CPU or heap evidence.

## Decision

Add explicit `ProfileCPU` and `ProfileHeap` helpers returning standard pprof bytes.

## Consequences

Editor diagnostics can attach standard profiles without introducing a custom format. CPU sampling remains bounded by the caller's duration.

## Alternatives considered

- Emit ad-hoc text counters, which cannot be opened by pprof tooling.
- Sample continuously, which adds overhead to ordinary runs.
