# Agent Note: Keeping room epochs with their table snapshots

Status: implemented

## Problem

A match can retain a [data table snapshot](2026-11-30-match-table-snapshots.md). A room that advances to another epoch and a data set that reloads can otherwise leave result and replay producers with mismatched metadata.

## Decision

`Room.StartWithData` changes the pinned snapshot together with the room epoch. `Room.MatchData` reads both in the same critical section. Ending a match leaves the pair available until a new match starts. Game code gives the pinned snapshot to the simulation and associates its version with the epoch in replay and result records.

A `ResultCommit` accepts the two numbers and returns them on its receipt. An idempotent retry must repeat the original numbers along with the grants. A commit carrying a different epoch or data version for the same match ID conflicts before applying any grants.

## Alternatives considered

Read the latest table snapshot when a match finishes. That requires less retained state, but a reload during a match can make its result identify the next generation's rules.

Set the room's data separately after calling Start. That gives callers a shorter start method, but another reader could observe the new epoch before its data is set.

## Consequences

The room retains one immutable snapshot until its next start or disposal. Game code that records the ended match can keep the pair while a subsequent match runs. The host can reuse the same transition when it manages room lifetimes.

## Verification

The end-to-end room test covers a refused start, a reload during a match, result submission after End, a new epoch with the new generation, and idempotent or conflicting retries of the old result.
