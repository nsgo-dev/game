# Agent Note: Data table spreadsheet bridge (`game datatable import` and editor TSV paste/copy) and CLI-only `excelize/v2` boundary

Status: implemented

## Problem

Designers who balance numbers in spreadsheets had no direct path into versioned YAML data tables without retyping cells one by one: the Data Table editor grid (`pkg/editor/datatable.go`, `pkg/editor/datatable_ui.go`) had no clipboard paste or TSV copy-out path, and the CLI (`internal/gamecli`) had no spreadsheet importer that converts `.csv` or `.xlsx` workbooks into canonical `version: 1` YAML validated against a project's Go row types. At the same time, reading `.xlsx` requires a workbook parser (`github.com/xuri/excelize/v2`), which must never leak into game binaries, `pkg/datatable` (kept [NSGo-free and headless](../architecture/2026-11-27-datatable-nsgo-free.md)), or `pkg/editor`, and `.xlsx` files must remain import-only rather than committed sources of truth.

## Decision

Add a spreadsheet bridge split across two surfaces while keeping canonical `version: 1` YAML as the sole committed and runtime format:

1. **Editor TSV paste and copy-out (`pkg/editor/datatable_tsv.go`, `pkg/editor/datatable.go`, `pkg/editor/datatable_ui.go`)**:
   - `ParseDataTableTSV` and `FormatDataTableTSV` implement RFC-style tab-separated parsing and formatting: quoted tabs, embedded newlines (`\r\n` normalized to `\n`), escaped quotes (`""`), CRLF/LF/CR row endings, preserved blank middle rows, ragged rows, and clear parse errors for unterminated quotes or trailing garbage after a closing quote.
   - Cell selection (`SetDataTableSelectedCell`) and rectangular range selection (`SetDataTableSelection`) drive `DataTableSelectionTSV` / `CopyDataTableTSV` (copying the active range, selected cell, selected row, or whole visible table to the clipboard via `Editor.WriteClipboard` or the attached UI scope).
   - `PreviewDataTablePasteTSV` / `PreviewDataTablePasteAt` / `PasteDataTableFromClipboard` anchor the pasted TSV at the selected cell, walk visible rows and append new rows past the end of the table, parse each cell through `RowType.ParseCellText` (when a row type is registered, producing the exact `*datatable.CellError` errors the grid shows) or inferred column kinds, and validate the resulting rows and primary keys before allowing apply. Ragged rows leave untouched trailing columns on existing rows intact and initialize missing columns on appended rows with the same deterministic defaults as `AddDataTableRow`.
   - `ApplyDataTablePaste` refuses while any cell or row error exists (leaving the document byte-for-byte untouched) and, when valid, applies all cell edits and added rows as one undo step via `swapDataTableCmd`.

2. **CLI import (`internal/gamecli/datatable.go`)**:
   - `game datatable import <input> <output.yaml>` supports `.csv` and `.xlsx` with `--sheet <name>` (defaulting to the first worksheet; refused on `.csv`) and `--header-rows <kinds>` (default `name`; `name` required; `comment`, `type`, and `side` optional in any order, duplicates and unknown kinds refused).
   - `normalizeDataTableArgs` accepts flags placed before or after `import <input> <output.yaml>`.
   - Header semantics: `comment` rows are ignored designer notes; `type` rows coerce cells to explicit kinds (`string`, `number`, `int*`, `uint*`, `float*`, `bool`, `duration`, `list`, `[]T`/`T[]`/`list<T>`, `expr`, `null`) while blank/omitted type cells infer values with `datatable.InferValue`; `side` rows validate `both`/`client`/`server` via `datatable.ParseSide` (keeping all game columns in the canonical YAML so [column visibility filtering](2026-12-02-datatable-column-visibility.md) strips per side in `game assets`) and drop `none`/`-` designer scratchpad columns.
   - Output is built exclusively through `datatable.NewDocument` + `AppendRow` + `Marshal` and verified with `datatable.ParseDocument`, guaranteeing canonical `version: 1` YAML and byte-identical re-runs.
   - Typed validation reuses the project editor's `-check` path from [data table checks](2026-11-30-datatable-check.md): when `<output.yaml>` lies inside a project with an editor command (`editorcmd.ProjectRoot` + `projectEditor`), `game datatable import` snapshots any existing output file, writes the candidate YAML, runs `<editor> -check <root>`, and rolls back (restoring the previous file or removing a newly created file) if validation fails.

3. **CLI-only scope of `github.com/xuri/excelize/v2` (`internal/gamecli/internal/datatablexlsx`)**:
   - The `.xlsx` reader (`ReadSheet`) lives in `internal/gamecli/internal/datatablexlsx`, the only non-test package importing `github.com/xuri/excelize/v2` (approved at v2.11.1 for CLI import only).
   - Go's `internal/` package visibility rule makes it a compile error for any package outside `internal/gamecli`—including `pkg/datatable`, `pkg/editor`, and game modules—to import `datatablexlsx`.
   - `internal/repocheck/headless_deps_test.go` (`TestRuntimePackagesDoNotDependOnExcelize`) and `internal/gamecli/datatable_test.go` (`TestRuntimePackagesDoNotLinkExcelize`) verify via `go list -deps` that `./pkg/datatable/...` and `./pkg/editor/...` never link `excelize`.
   - Tests generate `.xlsx` fixtures programmatically inside `t.TempDir()` rather than committing binary workbooks to the repository.

## Alternatives considered

1. **Read `.xlsx` directly in `pkg/datatable.LoadFile`**: lets games load workbooks at runtime without an import step. Rejected because binary `.xlsx` workbooks cannot be reviewed cleanly in text diffs (violating the repository's plain-text authored-files rule) and would link `excelize/v2` and its transitive dependencies into every game binary and dedicated server.
2. **Place the `.xlsx` helper in top-level `internal/datatablexlsx`**: keeps `excelize/v2` out of `pkg/` while letting multiple internal subtrees share it. Rejected because top-level `internal/` is visible to every package in the module (including `pkg/datatable` and `pkg/editor`), whereas `internal/gamecli/internal/datatablexlsx` follows the [repository layout](../architecture/2026-11-27-repository-layout-2.md) single-subtree helper rule and uses the Go compiler to enforce CLI-only visibility.
3. **Add a `--type` flag to `game datatable import` instead of delegating to `editorcmd -check`**: avoids running the project's editor command. Rejected because the CLI binary does not import a game's Go row structs; delegating to the project's editor command reuses the exact [typed check path](2026-11-30-datatable-check.md) (including primary keys, cross-table `ref` checks, `textkey` checks, and [schema constraints](2026-12-01-datatable-schema-constraints.md)) without duplicating registration.
4. **Use `encoding/csv` with `Comma = '\t'` for editor TSV parsing**: reuses the standard library parser. Rejected because `encoding/csv` silently skips blank lines between rows (dropping empty rows inside single-column spreadsheet selections) and treats unquoted embedded quotes strictly unless `LazyQuotes` is enabled; a small dedicated RFC-style TSV parser preserves blank middle rows, normalizes `\r\n` inside quoted cells, and reports exact row/column syntax errors.

## Consequences

- **Benefits**: Designers can copy/paste ranges between any spreadsheet and the Data Table editor with instant preview, grid-identical validation, and one-step undo, or import full `.csv`/`.xlsx` sheets deterministically into reviewed `version: 1` YAML verified against the game's Go types. Runtime packages (`pkg/datatable`, `pkg/editor`) stay completely free of `excelize/v2`, and no binary `.xlsx` fixtures are committed.
- **Costs**: `go.mod` adds `github.com/xuri/excelize/v2` (pure Go) for `cmd/game` / `internal/gamecli`. Typed validation during `game datatable import` invokes the project's editor command with `-check <root>`, which checks the whole project directory (catching cross-table `ref` issues too, but requiring other files in the project to be clean when importing inside a project with an editor command).
- **Verification**:
  - `pkg/editor/datatable_tsv_test.go`: tests `ParseDataTableTSV` / `FormatDataTableTSV` (quoted tabs, embedded newlines, escaped quotes, ragged rows, blank middle lines, syntax errors), paste preview & refusal on invalid cells/out-of-width/duplicate keys, single-step undo/redo via `swapDataTableCmd`, copy-out round-trip, and `nsgotest` UI interactions.
  - `internal/gamecli/internal/datatablexlsx/xlsx_test.go` and `internal/gamecli/datatable_test.go`: test every `--header-rows` combination, explicit `type` coercion vs `InferValue`, `side` filtering (`none`/`-`), deterministic byte-identical re-runs, programmatically generated `.xlsx` fixtures (default sheet, `--sheet`, missing sheet), typed validation + rollback via in-process `editorcmd.Run(-check)`, and `go list -deps` isolation.
  - `internal/repocheck/headless_deps_test.go`: enforces that `./pkg/datatable/...` and `./pkg/editor/...` never depend on `excelize`.
