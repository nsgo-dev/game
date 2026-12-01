### Added

- `pkg/jsonschema`: `ParseTag` and `Tag` expose the `schema` struct tag parser, and `Reflect` describes `encoding.TextMarshaler` and `encoding.TextUnmarshaler` types as JSON strings (#1336).
- `pkg/datatable`: `LoadYAML`, `LoadCSV`, `LoadJSON`, `MarshalYAML`, `SaveYAML`, `RowType`, and `Schema` support custom cell types implementing `encoding.TextUnmarshaler` and `encoding.TextMarshaler` (including named strings and structs), classifying them as `KindString` in `RowType` (#1336).
- `pkg/datatable`: `ErrConstraint` sentinel wrapped by `*CellError` when a cell or row violates a `schema` struct tag constraint (#1336).

### Changed

- `pkg/datatable`: `LoadYAML`, `LoadCSV`, `LoadJSON`, `RowType.ValidateCell`, `RowType.ValidateRow`, and `RowType.ValidateDocument` now enforce `schema` struct tag constraints (`required`, `const`, `enum`, `minimum`, `maximum`, `exclusiveMinimum`, `exclusiveMaximum`, `minLength`, `minItems`, `maxItems`) at load and validation time; tables whose row types already carried `schema` tags with out-of-range or missing values that loaded before are now refused with `ErrConstraint` (#1336).
