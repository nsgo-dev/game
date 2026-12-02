# Agent Note: Deterministic scene object diffs

Status: implemented

## Problem

Scene review had no exported structural comparison API. The editor's internal logic could identify object-level edits, but tools and future CLI review could not reuse it.

## Decision

`sceneformat.DiffObjects` flattens nested objects by stable ID and reports added, removed, and changed entries with copies of the before and after objects. It does not mutate either scene. The order is fixed by the documents, not by sorting IDs: removed and changed objects in the first scene's document order, then added objects in the second scene's document order, so a review lists changes where the reader meets them in the file.

Three pull requests added this comparison at once (#2317 and #2318 for hot reload, #2365 for review), each with its own `ObjectChange` and `DiffScenes`. The merge kept one implementation: `DiffObjects` computes the list, and `DiffScenes` groups the same changes into `SceneDiff.Added`, `Removed` and `Changed` for hot-reload callers. There is one `ObjectChange` type with a `Kind`.

## Alternatives considered

- Comparing YAML text was rejected because ordering and formatting obscure moves and field changes.
- Reusing editor-private helpers was rejected because CLI and tooling cannot depend on editor internals.
- Sorting changes by object ID was rejected because the order would not match the file a reviewer reads.

## Consequences

Editors and future `game diff` commands have a small reusable structural core. Objects compare with `reflect.DeepEqual` children included, so a parent whose child changed is reported as changed as well. Layer moves and the per-field descriptions landed later in [game diff review summaries](2026-12-02-game-diff-review.md), which also adds UID rename tracking, data-table diffs and CLI formatting.
