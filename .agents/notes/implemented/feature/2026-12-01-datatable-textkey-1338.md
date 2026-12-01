# Agent Note: Data Table `textkey` columns checked by `game check`, renamed by `game mv -text-key`, and previewed in the editor

Status: implemented

## Problem

Screens (`*.screen.yaml`) and cutscenes validated localization keys in `game check` and screens participated in `game mv -text-key`, while YAML data tables—where most player-facing item, monster, and skill names and descriptions live—had neither. Every `string` column looked identical to tooling, so a typo or a key missing from one locale passed CI and rendered as a raw key to players, and `game mv -text-key` left data table cells pointing at the old key.

## Decision

### `,textkey` struct tag and NSGo-free locale validation (`pkg/datatable`)

- `table:"<col>,textkey"` is valid only on `string` and `[]string` fields (including named string types), refused on all other types, repeated tags, and ignored (`-`) fields. `ColumnSpec.TextKey` and `RowType.TextKeyColumns()` expose the metadata to tools and editors alongside [primary keys and cross-table references](2026-12-01-datatable-ref-editor-1334.md).
- Empty `textkey` cells (omitted, `""`, or empty slice elements) are allowed by the localization check unless `schema:"required"` (and `minLength=1` / `minItems=1`) enforces presence through [shared `schema` tag constraints](2026-12-01-datatable-schema-constraints.md).
- `Registry.CheckFS` discovers version 1 YAML string tables (`version: 1`, `locale`, `strings`, `plurals`) grouped by project root (`game.yaml`, `nsgo.yaml`, or `go.mod`) using a small YAML-node reader inside `pkg/datatable` instead of importing `pkg/l10n`, preserving the [NSGo-free boundary](../architecture/2026-11-27-datatable-nsgo-free.md) (`pkg/l10n` imports `github.com/nsgo-dev/nsgo/core`). When a registry contains no `textkey` columns, no extra files are read.
- Once a table passes per-file schema/type and cross-table `ref` validation, `CheckFS` checks every non-empty `textkey` cell (scalar and sequence elements) against every discovered locale in that project and reports every missing `(row, column, key, locale)` with exact YAML line and column and screen-check wording (`row N (locale "<loc>"): <col> "<key>" is missing from locale "<loc>"`). When a project has no string tables, no missing-key errors are emitted (matching `gameui.CheckScreen`).

### Unified rename plan through the project editor command (`pkg/tooling/refs`, `pkg/editor/editorcmd`, `internal/gamecli`)

- `pkg/tooling/refs` adds `FieldDataTableTextKey`, `ScanOptions{DataTables *datatable.Registry}`, `ScanWith`, and `PlanRenameTextKeyWith`. When `ScanOptions.DataTables` matches a version 1 YAML data table, scalar and sequence elements in `,textkey` columns are recorded in `Project.TextKeys` with exact byte spans (`yamlSpan`), leaving non-`textkey` columns untouched. `PlanRenameTextKeyWith` builds one `refs.Plan` covering screens, YAML string tables, and matched data tables so `-dry-run` and `Plan.Apply` present and apply every edit atomically while preserving comments and quoting.
- `editorcmd.Run` adds headless `-rename-text-key dir [-dry-run] from to` (mutually exclusive with `-schema` and `-check`), using `opts.DataTables` just as `-check` does ([data table checks](2026-11-30-datatable-check.md)).
- `game mv -text-key` delegates to the project's editor command when one uses `editorcmd` (passing `-dry-run` through and `--` before `<from> <to>`), and falls back to `refs.PlanRenameTextKey` when no compatible editor command exists.

### Editor live preview and key completions (`pkg/editor`)

- `DataTableColumn.IsTextKey` drives the Data Table panel's `textkey` cell UI: the cell keeps its free-form `ui.Input`, adds a completion picker (`ui.Select[string]`) populated with every existing project localization key (`DataTableTextKeys` / `DataTableTextKeyCompletions`, appending on `[]string` via `AppendDataTableListTextKey`), and renders the resolved string for `Editor.ResolvedLanguage()` right next to the key (`ResolveDataTableTextKey`, resolving exact BCP-47 tags and primary-subtag matches such as `zh` -> `zh-Hans`, overlaying unsaved edits from `Editor.l10n`, and flagging missing non-empty keys).

## Alternatives considered

- **Import `pkg/l10n` directly in `pkg/datatable` to parse string tables**: Reuses `l10n.ParseYAML` directly, avoiding a small YAML-node helper. Rejected because `pkg/l10n` imports `github.com/nsgo-dev/nsgo/core`, which breaks `TestHeadlessPackagesDoNotDependOnNSGo` and dedicated-server headless builds.
- **Inspect Go struct tags from AST inside `game mv -text-key` instead of delegating to `editorcmd`**: Avoids running the project's editor command. Rejected for the same reason `game check` delegates to `editorcmd`: registrations can live in Go code or imported packages, and sharing `editorcmd.Options.DataTables` guarantees `game check`, `game mv -text-key`, and the editor grid always see identical pattern-to-row-type bindings.
- **Replace the `textkey` cell input with a closed `ui.Select` dropdown (like scalar `ref=<table>`)**: Prevents typos against existing keys. Rejected because authors regularly type new text keys before adding translations or clear optional `textkey` cells to empty; pairing `ui.Input` with a completion picker and inline resolved preview supports both workflows.

## Consequences

- **Benefits**: Missing data-table translations per locale fail `game check` in CI with exact YAML positions; `game mv -text-key` and `-dry-run` keep screens, string tables, and data tables synchronized in one lossless plan; editors show live localized text and completions inline while editing tables.
- **Costs and known limits**: `pkg/datatable` maintains a lightweight version 1 string-table key extractor that must stay aligned if a future `l10n.StringTable` schema version changes top-level keys. Projects without a compatible `editorcmd` command still rename screens and string tables on `game mv -text-key`, but skip typed data table cells until an editor command registers `Options.DataTables`.

## Verification

- `pkg/datatable/check_test.go`: tests `,textkey` acceptance on `string`/`[]string` and refusal on unsupported/repeated/ignored fields, `ColumnSpec.TextKey` / `RowType.TextKeyColumns`, per-locale missing-key errors with exact scalar and inline/block list positions, empty cells vs `schema:"required"`, and empty-locale / no-locale handling.
- `pkg/tooling/refs/datatable_textkey_test.go`: tests `ScanWith` and `PlanRenameTextKeyWith` rewriting a screen, two string tables, and two data tables (scalar, inline list, block list) in one plan while preserving comments, quoting, and non-`textkey` columns.
- `pkg/editor/editorcmd/editorcmd_test.go` and `internal/gamecli/refs_test.go`: test `-check` missing locale diagnostics, `-rename-text-key` with and without `-dry-run`, flag validation, and `game mv -text-key` editor-command delegation and fallback.
- `pkg/editor/datatable_textkeys_test.go`: tests `ResolveDataTableTextKey`, `DataTableTextKeys`, `DataTableTextKeyCompletions`, live `Editor.l10n` overlay, locale switching (`en` <-> `zh`/`zh-Hans`), and `nsgotest` UI preview updates and completion pickers.
