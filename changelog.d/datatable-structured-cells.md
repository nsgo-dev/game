### Added

- `pkg/datatable`: support structured YAML cells (nested structs, maps with string or `encoding.TextMarshaler`/`TextUnmarshaler` keys written in sorted key order, and slices of structs or maps) with nested unknown/duplicate field refusal, nested `CellError` paths (`rewards[1].count`), nested `schema` constraints, nested `ref`/`textkey` validation, JSON nested object decoding, CSV refusal pointing to YAML, and `KindMap` on `Document` (#1335).
- `pkg/editor`: display structured data table cells as compact summaries and edit them as inline YAML validated against the registered `RowType` with single-step undo/redo (#1335).
- `pkg/tooling/refs`: scan project asset paths and `,textkey` references inside nested data table structs, maps, and lists of structs (#1335).
