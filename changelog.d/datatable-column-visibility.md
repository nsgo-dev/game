### Added

- `game/pkg/datatable`: support `,server` and `,client` struct tag options with `Side` (`Both`, `Client`, `Server`), `ParseSide`, `ColumnSpec.Side`, `RowType.ColumnsForSide`, `MarshalYAMLSide`, `SaveYAMLSide`, `Document.FilterSide`, and `Document.MarshalSide` so tables can be deterministically stripped for a target side while loading back with the full row type (#1339).
- `game/pkg/project`, `game/pkg/tooling/assetbuild`, `game/pkg/editor/editorcmd`: add `assets.dataTables` targets (`in`, `out`, `side`) to `game.yaml` and `editorcmd` `-assets` delegation from `go tool game assets` so registered row types strip server-only columns from client builds and fail on any unregistered table under `in` (#1339).
