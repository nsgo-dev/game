# Agent Note: Localization CSV and gettext PO/POT exchange, key auditing, and editor import preview

Status: implemented

## Problem

Localization string tables in `pkg/l10n` were previously authored only as per-locale YAML files (`EncodeYAML` / `ParseYAML`) or flat `ExportCSV`/`ImportCSV` string maps without plurals or translator context. Studios exchanging translation batches with external translators or TMS platforms lacked:

1. Lossless, byte-stable CSV and GNU gettext PO/POT round trips over `l10n.StringTable` (including CLDR plurals, multi-line strings, and translator notes).
2. A CLI workflow (`game l10n export|import|keys`) that validates placeholders before merging returned translations and reports keys used in Go code, scenes, screens, cutscenes, and data tables that are missing from tables or unused.
3. Editor Localization panel Import/Export buttons with a changed-cells preview committed as one undo step.

## Decision

Add table-level CSV and pure-Go GNU gettext PO/POT exchange to `pkg/l10n`, share static key extraction across `game l10n` and `assetcheck` via `internal/l10nkeys`, expose the CLI under `internal/gamecli/l10n.go`, and add staged import preview and export to `pkg/editor/localization_panel.go`.

### Exchange format contracts

- **CSV (`ExportTablesCSV` / `ImportTablesCSV`)**:
  - Plain-string workspaces emit `key,context,<locales...>`; workspaces containing any CLDR plural key emit `key,plural,context,<locales...>` with one row per non-empty CLDR category (`zero`, `one`, `two`, `few`, `many`, `other`) in canonical order.
  - Spreadsheet formula injection (`=`, `+`, `-`, `@`, `\t`, `\r`) is neutralized by default via a bijective single-quote rule: export prepends `'` to any cell matching `^'*[=+\-@\t\r]` and import strips one leading `'` from any cell matching `^'+[=+\-@\t\r]`. Every string round-trips losslessly while spreadsheets never execute formula cells.
  - Imports bound input size to 64 MiB, strip an optional UTF-8 BOM, refuse non-canonical/duplicate locales, mixed string/plural keys, duplicate rows, and invalid message templates, and leave existing `ExportCSV`/`ImportCSV` unchanged for backwards compatibility.
- **Gettext PO/POT (`ExportPO` / `ImportPO` / `ExportPOT`)**:
  - Pure-Go parser and encoder with no third-party dependency and no timestamps, so repeated exports are byte-identical.
  - Message keys live in `msgctxt`, source strings in `msgid`, translator notes in `#.`, and source locations in `#:`.
  - All 30 CLDR integer cardinal rules in `plurals_cldr_gen.go` map 1-to-1 to deterministic `Plural-Forms: nplurals=N; plural=...;` headers ordered by `PluralCategories(locale)`.
  - When a locale's CLDR integer rule omits `zero` (e.g., English or Japanese explicit-`zero` overrides) or omits `other` (rules 5 and 26: `be`, `ru`, `uk`, `pl`) and a table defines that form, export emits a companion singular entry tagged `#. nsgo-plural-form: <category>` so translators can edit it in standard PO editors and round-trips preserve `StringTable` YAML byte-for-byte.
  - Strict parsing enforces a 64 MiB cap and refuses invalid C escapes, unclosed quotes, unescaped control characters, unknown keywords, negative or out-of-range `msgstr[n]` indices, duplicate keys/forms, and conflicting `Language:` headers. Entries marked `#, fuzzy` are reported in `POImportResult.Fuzzy` and skipped from automatic merge.
- **Validation and atomic merge (`ValidateTablePlaceholders` / `MergeStringTable`)**:
  - Imports refuse unknown locales, kind conflicts (string vs plural), dropped/extra `{placeholders}` or `select` branches, and placeholder style mismatches, naming both key and locale in errors.
  - `game l10n import` validates every target locale before writing, uses `os.OpenRoot` + `fs.ValidPath` for project-confined reads and atomic writes, and skips writing files whose canonical `EncodeYAML` bytes did not change.

### Key extraction and `game check` (`internal/l10nkeys`)

- Shared by `internal/gamecli` (`game l10n keys`, `game l10n export -format pot`) and `pkg/tooling/assetcheck` (`game check`), keeping `go/ast`, `go/parser`, and YAML walkers out of runtime `pkg/l10n` so WASM/Android release sizes are unaffected.
- Extracts string-literal keys from `Localizer.T`/`Plural`/`Format` and `Catalog.T`/`Plural`/`Format` in non-test `.go` files (guarding `Format` by receiver type hints or `l10n.Param` arguments so `time.Time.Format` is never matched), `*.screen.yaml`, `*.cutscene.yaml`, `*.scene.yaml` component `*Key` properties, and data tables (using `datatable.Registry` when provided or AST-discovered `table:"...,textkey"` structs otherwise).
- Follows `{@other.key}` references inside string tables transitively when computing unused keys.
- `assetcheck` checks Go and scene keys only for project roots that define at least one YAML string table, avoiding false positives on examples using inline `Catalog.Set` registrations.

### Editor Localization panel

- Adds **Import** and **Export** buttons to the Localization panel header (`OnLocalizationImport`/`OnLocalizationExport` hooks fall back to native `PickFiles`/`SaveFile`).
- `PreviewLocalizationImport` validates incoming CSV/PO bytes and stages a `LocalizationImportPreview` banner showing every changed cell (`locale`, `key`, `before -> after`) with **Apply Import** and **Cancel** buttons; `ApplyLocalizationImport` commits all changes via one `swapLocalization` undo command.

## Alternatives considered

1. **Add a third-party Go gettext PO library**: avoids writing a parser. Rejected because existing Go gettext packages are either unmaintained, omit strict escape/index validation, or tie plural indices to hardcoded 2-form assumptions instead of our CLDR 48.2 rule table; a self-contained ~450-line pure-Go codec keeps zero new dependencies and guarantees byte-stable round trips.
2. **Replace `ExportCSV`/`ImportCSV` signatures in place**: avoids two pairs of CSV functions. Rejected because `ExportCSV`/`ImportCSV` are already called and tested for flat `map[string]map[string]string` tables; keeping them intact and adding `ExportTablesCSV`/`ImportTablesCSV` preserves full API compatibility.
3. **Encode plurals in CSV as `key[one]` suffixes instead of a `plural` column**: keeps a fixed `key,context,<locales...>` header. Rejected because arbitrary YAML keys could collide with bracket suffixes; a dedicated `plural` column emitted whenever plurals are present is unambiguous and keeps plain-string tables on the `key,context,<locales...>` header.
4. **Place Go AST key scanning inside `pkg/l10n`**: keeps everything localization-related in one package. Rejected because `examples/caverun` and runtime games import `pkg/l10n`; pulling `go/ast`, `go/parser`, and `pkg/datatable` into `pkg/l10n` would pollute runtime dependency graphs and risk WASM/AAB size budgets.

## Consequences

- **Benefits**: Translators and CI pipelines can round-trip YAML string tables through CSV and GNU gettext PO/POT with byte-for-byte determinism, dropped placeholders are caught with exact key and locale before writing, typos in Go `T`/`Plural` calls fail `game check` and `game l10n keys`, and editors can inspect and undo an entire translation import in one step.
- **Costs and limits**: Dynamic Go keys (non-literal variables or concatenated expressions) cannot be extracted statically by `go/ast` and remain unchecked; PO companion entries for explicit `zero`/`other` forms rely on the `#. nsgo-plural-form:` extracted comment surviving TMS round trips (standard gettext preserves `#.` comments).
- **Verification**:
  - `pkg/l10n/po_test.go`: golden tests (`testdata/exchange_*.csv`, `exchange_*.po`, `exchange.pot`), byte-stable CSV/PO round trips across `en`/`ja`/`ru`/`ar`, formula guard bijection, all 30 CLDR plural headers, malformed PO rejection, and placeholder mismatch errors naming key and locale.
  - `internal/l10nkeys/scan_test.go` and `pkg/tooling/assetcheck/l10n_keys_test.go`: Go AST, scene, screen, cutscene, data table, `{@key}` reachability, and missing-key file:line diagnostics.
  - `internal/gamecli/l10n_test.go`: CLI export/import/keys round trips, unknown locale refusal, placeholder refusal, traversal refusal, shell completion, and generated `cli-reference.md`.
  - `pkg/editor/localization_panel_test.go`: `nsgotest` end-to-end Import/Export, changed-cells preview UI, single-step Undo/Redo, and before/preview/after screenshots.
