# Agent Note: Refuse new admissions when capacity is exhausted

Status: implemented

## Problem

Gameserver rooms had a per-room capacity but no process-wide room or member cap and no busy admission hook, so a host kept accepting matches after the ones it ran had fallen behind (#1696). The only process-wide limit was `Auth.MaxPeers` on each transport.

## Decision

`Rooms.SetCapacity(Capacity{MaxRooms, MaxMembers}, busy)` sets process-wide limits and an optional busy callback. `Create` and the join of a new member return `ErrServerBusy` past a cap or while `busy` reports true. A member already in the room keeps resuming through `Join`, and `Leave` and `Tick` are unchanged, so running matches drain.

The admission state (limits, callback, member count) sits under its own leaf mutex `admitMu`, not `rs.mu`. `List` and `Tick` lock `rs.mu` and then each room's `mu`, while `join` holds the room's `mu` when it counts a new member; taking `rs.mu` there would invert that order and deadlock against a concurrent `List` or `Tick`. The member cap is checked and the counter incremented in one `admitMu` section under the room lock, so two joins cannot both take the last seat.

The busy callback runs before any `Rooms` or `Room` lock is taken, so a callback that reads `List` or `MemberCount` cannot deadlock. The cost is one call per resume, whose result is ignored.

## Alternatives considered

- Reject every operation while busy: rejected because matches already running must keep resuming and drain.
- Infer load from the room count alone: rejected because tick overruns and external signals also have to refuse admission, hence the callback.
- Build the issue's `Runner.Load`, overrun-ratio window, readiness hysteresis and handshake refusal into this change: deferred to [Sliding-window load shedding, readiness hysteresis and handshake busy refusals](2026-12-01-server-load-shedding-hysteresis-1696.md), which plugs into this seam via `Rooms.SetLoad`, `NewHealthWith` and `RefuseWhenBusy`.
- Guard the counter with `rs.mu`: rejected for the lock-order reason above.

## Consequences

Matchmakers can route new work away from a full or overloaded host while its running rooms continue. Games may supply a custom `busy` callback through `SetCapacity` or wire `Runner.Load` through `SetLoad` ([Sliding-window load shedding, readiness hysteresis and handshake busy refusals](2026-12-01-server-load-shedding-hysteresis-1696.md)). Members are only added in `join` and only removed in `Leave`, and `Tick` closes only empty rooms, so the counter stays exact without a reconciliation pass.

## Verification

`capacity_test.go` covers the caps, a busy callback that refuses only new members, resumes while busy, the counter across leave and close, and a busy callback calling `List` while another goroutine runs `List` and `Tick`, which deadlocked with the lock order of the first draft.
