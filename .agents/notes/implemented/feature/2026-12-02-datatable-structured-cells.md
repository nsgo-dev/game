# Agent Note: Structured cells in YAML data tables

Status: implemented

## Problem

Data table cells previously accepted only scalars and flat lists of scalars (`classifyGoType`, `assignFromYAMLNode`, `yamlNodeFromValue`, `Document`, and `pkg/tooling/refs` all refused mappings and nested structs). Game records such as quest rewards, wave entries, and stat blocks had to be flattened into numbered columns (`reward1_item`, `reward1_count`, …) or split into manually joined tables.

## Decision

Extend `pkg/datatable`, `pkg/editor`, and `pkg/tooling/refs` to support nested structs, maps, and slices of structs or maps directly in version 1 YAML data tables (extending the untyped [Data Table editor](2026-11-25-datatable-editor.md) model):

- **Cell model (`ValueKind.KindMap`)**: `datatable.Value` gains `KindMap` (`"map"`) and `Map []Cell`, storing ordered mapping entries with the same `Cell{Key, Value}` representation rows already use. `RowTypeFor[T]` classifies nested structs and maps as `KindMap` (and `[]Struct` as `KindList` with `ElemKind: KindMap`), tracking visited struct types so recursive Go types terminate while runtime YAML/JSON depth is capped at `maxYAMLDepth` (32).
- **Strict nested validation and error paths**: Nested structs (named, inline, or embedded) reuse `table`/`json`/Go-name tag resolution, refuse unknown fields (`ErrUnknownField`), duplicate fields (`ErrDuplicateField`), merge keys (`<<`), shadowed columns, and nested `,key`, and enforce `schema` struct tags, `,ref=<table>` cross-table references (in both `Set.Reload` and `Registry.CheckFS`), and `,textkey` checks at every depth. Errors inside nested cells carry a structured nested path on `*CellError.Field` (such as `rewards[1].count` or `stats.hp`) and the full document path on `*loaderr.Error.Field` (`rows[0].rewards[1].count`) with the offending node's line and column.
- **Map key ordering and canonical style**: Maps accept `string`, named string, or `encoding.TextMarshaler`/`TextUnmarshaler` keys. `MarshalYAML` marshals each key to text, sorts entries lexicographically by marshaled key string, and refuses duplicate marshaled keys so output is deterministic across runs. Flat scalar slices stay inline (`[a, b]`); lists containing structs, maps, or nested lists encode in block style (one `- ` line per record); empty slices write `[]` and empty maps write `{}`. Mappings (nested structs and maps) write inline (`{item: gold, count: 50}`) when at depth `<= 2`, every value is a single-line scalar, and the inline encoding fits within 60 bytes; otherwise they write in block style.
- **CSV and JSON**: `LoadCSV` refuses nested fields (both populated and empty cells) with an error and fix pointing to YAML, introducing no custom delimiter syntax. `LoadJSON` decodes nested objects and arrays directly and reports nested paths.
- **Format stays at `version: 1`**: `FormatVersion` remains `1`. The YAML envelope (`version: 1` and `rows: [...]`) is unchanged, every existing version 1 table remains valid without migration, and the caller's Go row type defines each column's schema.
- **Editor and tooling**: In `pkg/editor`, structured cells render as compact clickable summary buttons (`{attack: 3, hp: 40}`, `2 items`) and expand on click to a monospace inline YAML input with Apply/Cancel controls, `RowType` validation, and single-step undo/redo. `pkg/tooling/refs` recurses into mapping and sequence cells to index asset paths and nested `,textkey` fields.

## Alternatives considered

- **Bump `FormatVersion` to `2` for tables with nested cells**: Bumping the envelope version would cleanly separate old and new readers, but every existing version 1 table has the exact same top-level shape (`version` + `rows`) and `LoadYAML` already interprets cell types from the Go row type `T`. Splitting versions for an additive cell-type capability would force unnecessary migrations without changing the document envelope.
- **Pack nested values into delimited strings or escaped JSON in CSV**: Encoding structure via custom delimiters (`;`, `|`, `#`) or JSON-in-CSV strings would make CSV accept nested fields, at the cost of unreadable diffs and brittle escaping. Keeping nested data in YAML preserves plain-text reviewability and single-format simplicity.
- **Inline flow style for all structs/lists or block style for all mappings**: Always using flow style produces unreadable multi-hundred-character lines for larger structs and multi-element reward lists; always using block style inflates compact `{item: gold, count: 50}` records across 3–4 lines each. Using block style for lists of records and a deterministic 60-byte single-line scalar threshold for mappings keeps diffs small and output canonical.

## Consequences

- **Benefits**: Designers can author rewards, stat blocks, and nested records directly in version 1 YAML tables with full schema validation, nested error paths, cross-table `ref` / `textkey` checks, lossless round-trip editing, and compact editor display.
- **Costs**: Tables with structured cells cannot be loaded from `.csv` exports (they must be stored as YAML or JSON). Deeply nested mappings (>32 levels) are rejected to bound recursion.
- **Verification**: `GOFLAGS=-race go tool nsgo test ./pkg/datatable`, `GOFLAGS=-race go tool nsgo test ./pkg/tooling/refs`, `GOFLAGS=-race go tool nsgo test -run 'TestDataTable|TestLocaleCatalogsComplete|TestNoHardcodedColor' ./pkg/editor`, `TestFormatConformance` with nested fixture in `testdata/weapons.yaml` and `docs/{en,zh}/formats.md`, and `FuzzLoadYAMLStructured`.
