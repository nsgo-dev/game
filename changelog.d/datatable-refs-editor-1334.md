### Added

- `game/datatable`: `Registry.CheckFS` checks cross-table `ref=<table>` columns (scalar and slice) across matched tables with YAML source positions, `RegisterNamedRowType`/`RegisterNamed` bind logical table names, and `ColumnSpec`/`RowType` expose primary-key and reference metadata (#1334).
- `game/editor`: Data Table editor renders target-key pickers and jump-to-row actions for `ref=<table>` columns, checks primary-key uniqueness on cell and row edits, and offers to rewrite all scalar and list references across tables in one undo step when a primary key is renamed (#1334).
