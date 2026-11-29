# Agent Note: Publish immutable datatable views

Status: implemented

## Problem

`Table.Rows` copied rows on every call and exposed its version separately. `applyReload` swapped the rows under the write lock but incremented `Version` after unlocking, so a reader could pair the new rows with the old version. A server match that reads balance data every tick therefore allocated a copy per read and had no way to pin, and tag, the data it used (#1700).

## Decision

`Table.View` captures the current row slice and version while holding the table read lock and returns them as one `View` value. `View.Rows` returns the shared slice, which callers treat as read-only, and `View.Version` identifies the load that produced it. `applyReload` now increments the version before releasing the write lock, so the read lock always sees a matching pair. Reload replaces the slice instead of writing into it, so an existing view stays valid and unchanged for as long as a holder keeps it; the old slice is freed by the garbage collector once no view refers to it.

## Alternatives considered

- Remove copying from `Table.Rows`: rejected because it would silently change the existing contract that callers may modify the returned slice.
- Return rows and version as two return values: rejected in favor of a named type that a match can store as one field and that later gains lookups without an API break.
- Publish rows and version through an `atomic.Pointer` instead of the existing `RWMutex`: not needed for one table, since the read lock is uncontended and allocation free; the multi-table `Set` snapshot proposed in #1700 is where an atomic pointer swap fits.

## Consequences

Match-like readers can retain a stable generation without per-read allocation. Callers must not modify `View.Rows`; nothing enforces it, and a mutation is visible to every holder of the same view. Existing `Rows` callers keep copy semantics. The multi-table `Set` snapshot and wiring a pinned view into `gameserver.Match` remain open in #1700.

## Verification

`pkg/datatable/view_test.go` checks that a view survives a reload and a failed reload unchanged, that rows and version agree while four readers race 200 reloads (meaningful under `-race`), and that `View` and `View.Rows` allocate nothing.
