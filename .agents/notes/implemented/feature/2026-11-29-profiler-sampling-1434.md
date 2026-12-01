# Agent Note: Runtime CPU and heap profiling

Status: implemented

## Problem

The profiler could show only marked zones and allocation totals, without Go runtime function and heap sampling.

## Decision

Expose thin `pkg/tooling/gamedebug` helpers around `runtime/pprof`: `StartCPUProfile` and `StopCPUProfile` for a start and stop control, and `WriteHeapProfile` for a heap snapshot written to any writer, next to the bounded `ProfileCPU` and `ProfileHeap` snapshots. `runtime/pprof` already refuses a second concurrent CPU profile with an error, so no extra lock guards the lifecycle.

The branch first added these to a stray `pkg/debug` package and an untitled `docs/{en,zh}/debug.md` page, after `pkg/debug` had moved to `pkg/tooling/gamedebug`; the helpers now live in `gamedebug` and the docs in the Runtime profiles section of `gamedebug.md`.

## Alternatives considered

- Building a custom sampler would duplicate runtime profiling and produce incompatible output.
- Starting profiles implicitly every frame would impose overhead and surprise release builds.

## Consequences

Editor and MCP layers can request standard pprof artifacts. Like `ProfileCPU`, the helpers are not stubbed under `-tags release`, since a shipped build can still be asked for a profile behind an explicit developer action. Profile summaries and path policy remain follow-up work. (The release-build behavior and follow-up summary/MCP/editor integration are updated in [sampled CPU and heap profiling](2026-12-01-profiler-cpu-heap-sampling-1434.md).)
