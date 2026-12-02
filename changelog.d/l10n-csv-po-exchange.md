### Added

- `game/pkg/l10n`: `ExportTablesCSV`, `ImportTablesCSV`, `ExportPO`, `ImportPO`, `ExportPOT`, `ValidateTablePlaceholders`, and `MergeStringTable` exchange versioned `StringTable` values in deterministic CSV and GNU gettext PO/POT formats with CLDR plural mapping, bijective CSV formula neutralization, strict escape validation, and placeholder/style checks (#1431).
- `game l10n`: `export` (`csv`, `po`, `pot`), `import` (validating placeholders against `-source`, refusing unknown locales, and preserving unchanged YAML files byte for byte), and `keys` (reporting used, missing, and unused keys across Go source, scenes, screens, cutscenes, and data tables) (#1431).
- `game/pkg/tooling/assetcheck`: `game check` reports missing localization keys referenced from Go `Localizer`/`Catalog` `T`/`Plural`/`Format` calls and scene component `*Key` properties at exact file and line whenever a project has YAML string tables (#1431).
- `game/pkg/editor`: Localization panel **Import** and **Export** buttons with a changed-cells preview before applying the imported batch as a single undoable step (#1431).
