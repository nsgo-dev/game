### Added

- `game/l10n`: add styled localization placeholder syntax `{name, style[, option]}` (`number`, `integer`, `percent`, `compact`, `list`, `duration`) backed by `golang.org/x/text/message`, `golang.org/x/text/number`, `golang.org/x/text/language/display`, and generated CLDR 48.2 compact/list/duration rules (`tools/cldrformat`), with `FormatInteger`, `FormatCompact`, `FormatList`, `FormatListOr`, `LanguageNameIn`, `Decimals`, `LatinDigits`, `Catalog.SetLatinDigits`, `ParsePlaceholders`, and `CheckPlaceholderStyles` while keeping plain `{name}` placeholders unchanged (#1424).
- `game/gameui`: `SettingsMenu` fills missing `SettingsLocale.Label` entries using `l10n.LanguageName` (#1424).
- `game/tooling/assetcheck`: `game check` refuses localization keys whose placeholder styles differ across locales (#1424).

### Changed

- `game/l10n`: `FormatNumber`, `FormatPercent`, and `FormatDuration` now take variadic `NumberOption` options (`Decimals`, `LatinDigits`) instead of a positional `decimals int`, use `golang.org/x/text/number` for locale grouping, decimals, percent signs, and native numbering systems, and `ValidateStringTable` refuses unknown placeholder styles or invalid options (#1424).
