# Agent Note: Localization message syntax for select, inline plurals, and key references

Status: implemented

## Problem

`pkg/l10n` previously supported only plain `{name}` and styled `{name, style[, option]}` placeholders inside flat `strings` entries or whole-key `plurals` maps. A single message could not carry two independent counts (`"{player} found {coins} coins and {gems} gems"`), grammatical gender or speaker agreement (`{g, select, female {...} male {...} other {...}}`), or reuse of another localized key such as an item name (`"Requires {@item.sword.name}"`). Broken braces were silently rendered as raw text at runtime instead of failing on table load, `game check` did not compare placeholder names or `select` branch keys across locales, and the editor's Localization panel could not preview formatted templates with sample arguments.

## Decision

### Message syntax and strict load-time parser (`pkg/l10n/message.go`, `pkg/l10n/catalog.go`, `pkg/l10n/yaml.go`)

- **ICU MessageFormat subset**: Every template in `strings` and every form in `plurals` accepts:
  - Plain `{name}` and styled `{name, style[, option]}` placeholders (preserving the contract from [locale-aware formatting](2026-11-29-locale-formatting-1424.md)).
  - Inline plurals `{n, plural, [offset:N] =0 {...} one {# ...} other {...}}`, matching exact `=N` values against the raw count before applying CLDR 48.2 cardinal rules ([CLDR plural rules](../bug-fix/2026-11-28-l10n-cldr-plural-rules.md)) to `n - offset`. Inside a plural branch (including inside nested `select` blocks), `#` formats `n - offset` with the locale's `number` style, honoring `Catalog.SetLatinDigits`.
  - Select choices `{g, select, female {...} male {...} other {...}}`, matching `formatArgValue(arg)` against branch keys and falling back to `other`.
  - Arbitrary nesting of `plural`, `select`, styled placeholders, and `{@key}` references, capped at `maxMessageDepth = 32` to guard against pathological inputs and fuzz cases.
  - Same-locale key references `{@other.key}`, evaluated along the BCP-47 fallback chain with the caller's `args` under a single read lock. Diamond references are permitted; cycles are refused statically on load (`ValidateStringTable`, `ParseYAML`, `LoadYAML`, `ApplyStringTable`, `LoadJSON`) via 3-color DFS (both within a table and against the merged locale table before mutating the catalog) and bounded at runtime (`maxRefDepth = 16`, `maxRefExpansions = 1024`, `maxRefOutputBytes = 1 MiB`, plus active call-stack check) to guard against programmatic `Catalog.Set` cycles, cross-locale fallback cycles, and exponential DAG amplification bombs.
- **Brace escaping boundary**: At top level, `{{` and `}}` remain literal `{` and `}`, and apostrophes (`'`) remain ordinary text so English and French contractions or quoted placeholders like `"Deleted '{name}'"` never change meaning. Inside a `plural` or `select` branch body, `}` always closes the branch so consecutive closing braces such as `other {# coins}}` and nested `other {{n, plural, one {#} other {#}}}}` parse unambiguously.
- **Strict load-time parsing**: `ParseYAML`, `LoadYAML`, `LoadJSON`, `ValidateStringTable`, and `EncodeYAML` parse every template into a pre-parsed AST stored on catalog entries. Malformed braces, empty placeholders, missing `other` branches, unknown or duplicate selectors, and invalid references fail immediately with `*TemplateError` (carrying the 1-based UTF-8 rune column) wrapped in `*loaderr.Error` (carrying file, line, column, field path, and fix). `Catalog.Set` and `Catalog.SetPlural` parse best-effort and fall back safely if handed legacy unparsed strings.
- **Unified evaluation API**: `Catalog.Format(locale, key, args...)` and `Localizer.Format(key, args...)` evaluate any template; `Catalog.T`, `Catalog.Plural`, and `Localizer.T` delegate to `Format` while preserving existing behavior.
- **Downstream helper alignment**:
  - `ParsePlaceholders` walks the parsed AST to return all formatting placeholders (including inside `plural`/`select` branches) without classifying `plural`/`select` as formatting styles, so `CheckPlaceholderStyles` never falsely flags `{coins, plural, ...}` in `en` alongside `{coins}` in `ja`.
  - `StripPlaceholders` (used by `StringTable.CollectChars` for bitmap font baking) keeps visible literal text across every `plural`/`select` branch while dropping syntax keywords, selectors, `#`, and `{@key}` tokens.
  - `PseudoLocale` pseudolocalizes literal text inside `plural`/`select` branches while preserving valid template syntax.
  - `ValidatePlaceholders` keeps exact-count checks for non-branching templates and compares placeholder and `select`-key sets when inline branching is present.

### Tooling and editor integration (`pkg/tooling/assetcheck/screen.go`, `pkg/editor/localization_panel.go`)

- **Cross-locale parity in `game check`**: `CheckMessages` compares each locale's placeholder set (including inline `plural` and `select` variable names) and `select` branch keys against the base locale (`"en"` when present, otherwise the first sorted locale) across shared keys, reporting missing and extra items. `CheckMessageRefs` audits unknown `{@key}` targets and cross-file or cross-locale reference cycles. `assetcheck` wires both alongside `CheckPlaceholderStyles` with YAML file and line reporting.
- **Localization panel preview**: `Editor` exposes `LocalizationPreview`, `LocalizationPreviewWithSampleArgs`, `LocalizationPreviewOpen`/`SetLocalizationPreviewOpen`, and `LocalizationPreviewArgs`/`SetLocalizationPreviewArgs`. The Localization panel adds a **Preview** toggle, a sample-arguments bar (`name=Ada, count=3, g=female`), and live per-cell formatted previews (displaying template parse or cycle errors inline).

## Alternatives considered

1. **Adopt an existing Go ICU MessageFormat package (`gotnospirit/messageformat`, `iawaknahc/gomessageformat`, or `nicksnyder/go-i18n/v2`).**
   - Strongest argument: avoids writing and maintaining a bespoke recursive-descent parser.
   - Rejected because none of the existing Go packages fit `pkg/l10n`'s strict contract: `go-i18n` uses Go `text/template` rather than ICU `plural`/`select`; `gotnospirit/messageformat` is long unmaintained and lacks CLDR 48.2 rules; ICU-strict parsers use apostrophe quoting (`'{...}'`) which breaks existing `{{`/`}}` escaping and English/French quoted placeholders (`"Deleted '{name}'"`), cannot reuse `pkg/l10n`'s existing `{name, style[, option]}` formatters (`compact`, `list`, `duration`, `latin`) or CLDR 48.2 plural rules, do not support `{@key}` references or 1-based rune column `loaderr` integration, and add external module weight to WebAssembly builds.
2. **Adopt ICU apostrophe quoting (`'{'`, `'}'`, `'#'`) for literal braces inside templates.**
   - Strongest argument: allows literal `{`, `}`, and `#` directly inside `plural`/`select` branches following ICU TR35.
   - Rejected because existing string tables in `pkg/editor/locales/` and game templates contain ordinary single quotes adjacent to placeholders and text (for example `'{name}'`), which ICU apostrophe quoting would silently stop interpolating, breaking backward compatibility with existing tables.
3. **Treat inline `{n, plural, ...}` as a placeholder style `"plural"` in `CheckPlaceholderStyles`.**
   - Strongest argument: reuses `CheckPlaceholderStyles` without distinguishing branching constructs from formatting styles.
   - Rejected because languages without noun plural inflection (such as Japanese and Chinese) legitimately translate `{coins, plural, one {# coin} other {# coins}}` as `{coins}枚`, which must pass `game check` as long as the placeholder name `coins` is present.

## Consequences

- **Benefits**: Translators can express multiple counts, grammatical gender agreement, nested choices, and shared item/term references in a single key with zero extra module dependencies and negligible WebAssembly binary impact. Broken templates and reference cycles fail fast at load time with file, line, key, and column; `game check` catches cross-locale placeholder, `select`-key, and reference drift; and the editor previews complex messages live. Existing YAML and JSON string tables behave identically.
- **Costs**: `pkg/l10n` owns a dedicated ~450-line recursive-descent parser and AST evaluator (`pkg/l10n/message.go`) that must stay aligned with `StripPlaceholders`, `PseudoLocale`, `ParsePlaceholders`, and `ValidatePlaceholders`. Literal `{`, `}`, or `#` cannot be written directly inside a `plural`/`select` branch without moving them outside the branch or referencing another key.
