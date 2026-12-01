# Agent Note: Shared `schema` tag constraint contract and `TextUnmarshaler` cells in `datatable`

Status: implemented

## Problem

Row types in `pkg/datatable` could declare constraints through `schema` struct tags (`required`, `const`, `enum`, `minimum`, `maximum`, `exclusiveMinimum`, `exclusiveMaximum`, `minLength`, `minItems`, `maxItems`), which `datatable.Schema` emitted via `jsonschema.Reflect` for editor language servers. However, `LoadYAML`, `LoadCSV`, `LoadJSON`, `RowType.ValidateCell`, and `RowType.ValidateRow` ignored those tags completely, so values flagged by the JSON Schema still loaded at runtime and passed editor grid and `game check` validation. In addition, custom cell types implementing `encoding.TextUnmarshaler` were bypassed on named strings (via `SetString`) and rejected as unsupported on structs.

## Decision

`pkg/jsonschema` exports `Tag` and `ParseTag(reflect.StructField)` as the single parser for `schema` struct tags, used by both `jsonschema.Reflect` and `pkg/datatable`'s `structPlan` builder. Because `datatable` already imports `jsonschema` and both packages stay [NSGo-free](../architecture/2026-11-27-datatable-nsgo-free.md), sharing the parser adds no dependency edge and keeps schema emission and runtime enforcement locked to one grammar.

### Shared constraint contract

- **Parse-time validation**: `buildStructPlan` parses every non-ignored field's `schema` tag through `jsonschema.ParseTag`. A malformed `schema` tag fails plan construction in `LoadYAML`, `LoadCSV`, `LoadJSON`, `MarshalYAML`, `RowTypeFor`, and `Schema`.
- **Presence (`required`)**: `required` is enforced at row level after decoding the row's cells—by key presence in YAML, JSON, and `RowType.ValidateRow` / `ValidateDocument`, and by column presence in the header row for CSV tables with at least one data row. Empty tables (zero rows) pass in all three formats.
- **Value constraints**: `const`, `enum`, `minimum`, `maximum`, `exclusiveMinimum`, `exclusiveMaximum`, `minLength` (Unicode rune count), `minItems`, and `maxItems` are checked immediately after cell conversion in `LoadYAML`, `LoadCSV`, `LoadJSON`, `RowType.ValidateCell`, and `RowType.ValidateRow`. Omitted optional fields and nil pointer cells skip value constraints, matching JSON Schema draft-07 semantics for absent properties and `datatable`'s nullable pointer semantics. `float32` bounds within `float32` range compare at `float32` precision so canonical decimal literals such as `0.3` do not fail due to binary32-to-float64 promotion.
- **Error shape**: Every violation returns a `*CellError` wrapping `datatable.ErrConstraint`. The three loaders wrap that `*CellError` in `*loaderr.Error` with file, line, column, document path (YAML/JSON), and an actionable fix. `Registry.CheckFS` inherits the check through `RowType.ValidateDocument` ([data table checks](2026-11-30-datatable-check.md)).

### Custom text cell types

- **Decoding**: `assignFromYAMLNode`, `assignFromAny`, and `assignFromString` check `encoding.TextUnmarshaler` (value or pointer receiver) after unwrapping pointers and before the slice and Go kind switches, so named string types and structs both run `UnmarshalText`, while slices of text types (`[]Element`) still split/iterate element-wise.
- **Encoding**: `MarshalYAML` (`yamlNodeFromValue`) checks `encoding.TextMarshaler` after unwrapping pointers and writes the result as a YAML string scalar, preserving deterministic round trips.
- **Editor and schema parity**: `classifyGoType` reports `encoding.TextUnmarshaler` types as `KindString` (and slices of them as `KindList` with `ElemKind: KindString`) so the editor grid edits them as text and validates edits through `ValidateCell` / `ParseCellText`. `jsonschema.Reflect` and `jsonschema.ParseTag` treat types implementing `encoding.TextMarshaler` or `encoding.TextUnmarshaler` as JSON strings unless overridden in `Options.Types`, so `datatable.Schema` emits `type: string` instead of an object `$ref` and accepts string `const`/`enum` constraints on them.

## Alternatives considered

- **Re-parse the `schema` tag inside `pkg/datatable` without touching `pkg/jsonschema`**: Avoids exporting `jsonschema.Tag` and `ParseTag`. Rejected because two independent parsers for the same tag syntax will inevitably drift when a new keyword or parsing edge case is added.
- **Run `jsonschema.Schema.Validate` inside every `datatable` loader**: Guarantees keyword parity automatically. Rejected because `LoadCSV` and `LoadJSON` have different coercion rules (delimited CSV slices, case-insensitive columns, nullable pointers, `time.Duration`), running full schema reflection per load adds overhead, and `jsonschema.ValidationError` does not carry CSV/YAML/JSON cell line/column positions or `*CellError` / `*loaderr.Error` fixes.
- **Enforce value constraints on omitted optional fields as well**: Would catch zero-value defaults such as omitted `hp` when `minimum=1`. Rejected because it contradicts JSON Schema draft-07 (`required` is the explicit presence keyword) and breaks schema/loader agreement on rows that intentionally omit optional columns.

## Consequences

- **Benefits**: One `schema` tag drives editor autocompletion, language-server diagnostics, `game check`, editor grid validation, and all three runtime loaders (`LoadYAML`, `LoadCSV`, `LoadJSON`). Game authors can now use domain types (colors, versions, validated IDs, elements) as table cells with lossless YAML round-tripping and grid editing.
- **Costs and known limits**: Existing tables whose Go row structs already carry `schema` tags with out-of-range or missing required values will now fail to load with `ErrConstraint`. `UnmarshalText` can enforce richer domain rules than JSON Schema expresses, so a string that passes `type: string` in the schema can still fail `UnmarshalText` at load time.

## Verification

- `pkg/jsonschema/jsonschema_test.go`: `TestParseTag` and `TestReflectTextMarshaler` cover every tag keyword, malformed tag errors, and `TextMarshaler` reflection.
- `pkg/datatable/constraints_test.go`: `TestConstraintsEnforcedAcrossFormatsAndValidateCell` verifies every constraint across YAML, CSV, JSON, `ValidateCell`, `ValidateRow`, `ValidateDocument`, `ParseCellText`, and `CheckFS` (checking `*loaderr.Error` line/fix, `*CellError`, and `errors.Is(_, ErrConstraint)`); `TestTextUnmarshalerNamedStringAndStruct` verifies named strings, structs (value and pointer receivers), pointers, slices, `MarshalYAML` round-trip, `classifyGoType`, and `Schema`; `TestSchemaAndLoaderAgreeOnConstraintsAndTextTypes` asserts `Schema.ValidateYAML`, `LoadYAML`, and `ValidateDocument` agree on the same valid and invalid fixtures.
