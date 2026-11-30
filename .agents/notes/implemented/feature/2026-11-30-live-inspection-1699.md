# Agent Note: Live inspection admin contract

Status: implemented

## Problem

Operators lacked a shared authenticated HTTP contract for inspecting live matches, rooms, peers, and runtime health without exposing profiling on player-facing listeners.

## Decision

Add `pkg/online/inspect` with provider-neutral JSON snapshot types, an authorization middleware hook, runtime memory/goroutine stats, and opt-in net/http/pprof routes. A nil `Authorize` refuses every route, as `gameserver.NewInspector` does with a nil callback, each request reads the provider and the runtime afresh, and the runtime view uses the same `heapBytes` and `numGC` keys as `gameserver.RuntimeInfo`, so the two inspectors share one operator-facing shape.

## Alternatives considered

- Mounting pprof unconditionally would expose sensitive runtime diagnostics on any listener.
- Coupling the package to a specific server or room implementation would prevent reuse across backends.
- Allowing every request when `Authorize` is nil: not taken, because a forgotten callback would expose pprof and server state to anyone who reaches the listener.
- Encoding the views once when the handler is built: not taken, because an operator inspecting a misbehaving server needs the current state, not the state at startup.

## Consequences

Server integrations can mount read-only admin views with their own auth and data providers. Match state dumps and mailbox-specific inspection remain provider responsibilities.

## Verification

Focused HTTP tests cover authorization, refusal without an `Authorize` callback, views that change between requests, the runtime keys, and pprof absence by default.
