# Agent Note: Serialize room selection and admission

Status: implemented

## Problem

The dedicated server example selected a room from `Rooms.List`, then called `Join`, or created a room when the list had no seat. Concurrent peer events could choose the same last seat, receive `ErrRoomFull`, or create multiple rooms for one wave of admissions. Each caller had to duplicate the selection policy.

## Decision

`Rooms.JoinOrCreate` serializes the select-and-admit operation for its callers. It selects the lowest-numbered public waiting room without a password that has a free seat and otherwise creates a public room with the requested capacity. A direct caller can still fill a selected room between the snapshot and `Join`, so `ErrRoomFull` or `ErrRoomNotFound` retries the selection. Running, private and password rooms are excluded; `Join` would refuse a password room with `ErrPasswordRequired`, so selecting one would fail the call instead of opening a room. Existing `Join`, `Create`, and room callbacks retain their lock and admission behavior.

## Alternatives considered

- Keep the selection in each transport loop. This avoids another method, but duplicates policy and leaves every listener with the same race.
- Hold the manager lock while invoking `Join`. This would make selection atomic but would hold a global lock across match-handler callbacks and invert the existing callback lock boundary.

## Consequences

Concurrent transport events can share waiting room capacity without opening duplicate rooms through this helper. Direct calls to `Create` and `Join` remain available for callers that need explicit rooms. The helper does not start matches or route packets. Host orchestration and router ordering remain separate work. `QuickJoin` (#1321) is the mode-aware counterpart and has its own lock; `JoinOrCreate` serves servers that do not configure `Rooms.Modes` and does not read a room's mode.

## Verification

A concurrent test admits twelve peers into three four-seat rooms under the race detector. A second test confirms private and running rooms are skipped in favor of the lowest waiting public room, and a third that a password room is skipped and a new room opens.
