# Agent Note: Immutable datatable views

Status: implemented

## Problem

`Table.Rows` copied data on every read, and `Version` could be observed separately from rows during reload. A running match could therefore allocate unnecessarily or combine rows and versions from different reload generations.

## Decision

`Table.View` reads the shared row slice and version under one read lock and returns them together. Callers treat the slice as immutable and pin it for a match or replay. `Rows` keeps its copying compatibility behavior.

## Alternatives considered

Replacing `Rows` with a shared slice would break callers that mutate returned data. Reading `Rows` and `Version` separately leaves a reload race between observations.

## Consequences

Matches can avoid per-tick allocations and hold a stable table generation while future reloads publish new rows. The broader multi-table `Set` and server match integration remain follow-up work.

## Verification

Tests cover matching initial rows/version and shared view semantics. `go tool nsgo test` and `go tool nsgo check` pass for `pkg/datatable`.
