# Agent Note: Data Table cross-table reference checks, editor pickers, and single-undo key rename

Status: implemented

## Problem

[Primary keys](2026-11-30-datatable-primary-keys.md), [set-level reference checks](2026-11-30-match-table-snapshots.md), and [per-file typed table checks](2026-11-30-datatable-check.md) left two gaps tracked by #1334:

1. `datatable.Registry` did not expose primary-key or `ref=<table>` metadata on `ColumnSpec`/`RowType` or map file patterns to logical table names, so `Registry.CheckFS` could not validate cross-table `ref=<table>` links during `game check` and the [Data Table editor](2026-11-25-datatable-editor.md) could not tell which columns were keys or references.
2. In the Data Table editor, `ref=<table>` columns edited as plain text with no target-key picker or jump-to-row navigation, cell edits did not enforce document-wide primary-key uniqueness, and renaming a referenced primary key left other tables dangling unless rewritten manually across files.

## Decision

### Shared key/reference metadata and logical table names (`pkg/datatable`)

- `ColumnSpec` exposes `Key` (`bool`) and `Ref` (`string`), and `RowType` adds `KeyColumn() (ColumnSpec, bool)` and `RefColumns() []ColumnSpec` sourced directly from `buildYAMLPlan`.
- `Registry` gains `RegisterNamedRowType[T]` / `RegisterNamed(name, pattern, rt)` and `TableName(filePath)`. An explicit table name wins (refusing duplicate names on distinct patterns); entries registered without an explicit name default to the matched file's basename without `.yaml`/`.yml`.
- `Registry.CheckFS` runs a two-pass check while preserving walk order and the one-problem-per-file contract: pass 1 validates every matched `.yaml`/`.yml` file and indexes valid tables' primary keys by resolved table name (marking any failing table as broken so cascading ref errors are suppressed); pass 2 checks every scalar and slice `ref=<table>` column against those indexes and locates dangling references with `Document.cellErrorPosition`.

### Editor pickers, jump-to-row, and single-undo-step key rename (`pkg/editor`)

- `DataTableColumn` carries `ElemKind`, `IsKey`, and `RefTable`. `SetDataTableCell` and `AddDataTableRow` validate document-wide key uniqueness when the registered row type declares a primary key, and `AddDataTableRow()` with empty cells generates a unique default key.
- `DataTableRefTargets(refTable)` resolves every addressable primary-key row across registered tables matching `refTable` (reading the open table from memory so unsaved keys appear immediately). Scalar `ref` columns render a `ui.Select[string]` of target keys (flagging dangling values) plus a jump button; list `ref` columns keep the list input and add an inline key picker (`AppendDataTableListRef`) plus a jump button. `JumpToDataTableRef` opens the target table (undoably) and highlights the target row (`DataTableSelectedRow`).
- Editing a primary key cell detects scalar and list references to the old key across registered tables and surfaces a dismissible banner (`DataTableKeyRenameOffer`). Accepting **Rewrite References** (`ApplyDataTableKeyRenameRefs`, or calling `RenameDataTableKey(..., true)` directly) builds a single `dataTableKeyRenameCmd` that patches every referencing YAML file through `Document.SetCell` + `Document.Marshal` (preserving comments and untouched lines) and writes the open table and updated files atomically. `History.replaceLastCommand` replaces the just-executed key-edit command in place so one `Undo` restores the open table and every rewritten file byte-for-byte.

## Alternatives considered

- **Require a separate `datatable.Set` inside `editorcmd.Options` for cross-table checks and editor pickers.** Rejected because projects already pass `editorcmd.Options.DataTables` (`*datatable.Registry`) and glob patterns (`data/dungeons/*.yaml`); adding optional explicit names with a filename-stem default keeps one registration surface for both `game check` and the editor.
- **Push reference rewrites as a second History command after the key cell edit.** Rejected because #1334 requires renaming a key and rewriting its references to revert in one undo step; leaving them as two commands would make a single Undo restore dangling references.
- **Leave the open key table dirty in memory while writing referencing files to disk.** Rejected because disk would hold updated references pointing at the old key until a separate Save, breaking `game check` and losing consistency when jumping to another table. Writing both atomically inside `dataTableKeyRenameCmd` and snapshotting `beforeBytes`/`beforeSaved` keeps disk consistent and Undo byte-exact.

## Consequences

- `game check` (via `Registry.CheckFS`) catches dangling scalar and list `ref=<table>` values with exact YAML line and column positions alongside per-file errors.
- Any `ref=<table>` column on a row type registered in `Registry` now requires its target table to exist in the checked filesystem with a matching primary key type (matching `datatable.Set.Reload`).
- Key-rename reference scanning walks registered YAML files in the project on key edits; large projects with many tables perform one read-only scan per primary-key rename, while ordinary non-key cell edits do no extra work.
- One-step Undo for key renames relies on `History.replaceLastCommand`, and clearing the pending offer on any subsequent table mutation prevents stale command replacement.

## Verification

- `pkg/datatable/check_test.go`: verifies `ColumnSpec.Key`/`Ref`, `RowType.KeyColumn`/`RefColumns`, `RegisterNamedRowType`/`TableName`, `CheckFS` exact positions for scalar dangling refs, list dangling refs, and duplicate keys, missing/incompatible target errors, and broken-target cascade suppression.
- `pkg/editor/datatable_refs_test.go`: verifies `nsgotest` UI scalar and list `ref` pickers, jump-to-row highlighting and undo, interactive key-rename banner -> **Rewrite References** -> lossless 1-line diffs -> single-step Undo/Redo byte-for-byte restoration across files, integer key/ref type preservation, duplicate-key refusal, and unique default keys on `AddDataTableRow`.
