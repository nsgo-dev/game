### Added

- `game/editor`: added RFC-style TSV paste with interactive rectangle/added-row preview, `RowType.ParseCellText` validation refusal, single-step undo (`swapDataTableCmd`), and TSV copy-out for spreadsheet round-trips in the Data Table panel (#1337).
- `cmd/game`: added `game datatable import <input> <output.yaml>` (`--sheet`, `--header-rows name,comment,type,side`) to import `.csv` and `.xlsx` spreadsheets into deterministic `version: 1` YAML data tables with project typed-check validation and rollback, keeping `github.com/xuri/excelize/v2` strictly isolated to a CLI-only internal package (#1337).
