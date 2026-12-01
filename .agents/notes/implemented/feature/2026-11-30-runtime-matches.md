# Agent Note: Runtime match start pins current tables and initial matches start prepared

Status: implemented

## Problem

The [host change](2026-11-30-server-host-1318.md) gave `Runner` a `Start` for matches added during a run. Three gaps were left in how `Run` and `Start` prepare a match. `Start` gave a match the [table snapshot](2026-11-30-match-table-snapshots.md) that `Run` had pinned when it began, so a room started after a successful `datatable.Set` reload still ran on the old generation, although `Runner.Data` promises the current generation to every starting match. `Run` named each initial match and launched its goroutine in one loop, so an `OnStop` of the first match could run while `Run` was still writing the name of the second, a data race. And a match listed twice in `Matches` got two goroutines stepping the same state.

## Decision

`Start` pins `Runner.Data.Current()` for a match that has no explicit `Match.Data`, at the moment it starts. `Run` checks every initial match, names it and pins its snapshot in one pass, and only then starts the goroutines. `Run` refuses, before starting anything, a `Matches` list that contains the same match twice.

## Alternatives considered

- Keep pinning the generation that `Run` began with for every match. A long-running server would then never pick up a reload for new rooms, which is the reason to reload while serving.
- Make `Start` return an error, as the first version of this change did, for a stopped match or a runner that is not running. `Host` and its tests already depend on the no-op stop that `Start` returns in those cases, and the host decides room lifetimes, so an error adds nothing it acts on.

## Consequences

A room started after a reload records the new `Match.Data.Version()` in its results, while matches already running keep the generation they pinned. Initial match callbacks see every initial match fully prepared. A duplicate in `Matches` is a configuration error reported by `Run`.

## Verification

The table snapshot test reloads between the initial match and a match added with `Start` and checks both generations. Runner tests check that an initial match's `OnStop` sees the second match already named, that a duplicate match is refused before anything starts, and that a crash in a match added with `Start` makes `Run` wait for its `OnStop`.
