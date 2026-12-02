# Agent Note: Unicode UAX #14 line breaking, ellipsis, and measured multi-line labels

Status: implemented

## Problem

`pkg/text` wrapped lines only at ASCII spaces and tabs and otherwise split words rune by rune, breaking CJK text with prohibited punctuation (`。`, `」`) at the start of lines, leaving Thai/Lao runs unbreakable, ignoring soft hyphens (`U+00AD`) and non-breaking spaces (`U+00A0`), and lacking `Overrun`/ellipsis and `MaxLines` across bitmap, SDF, rich, and platform layouts. In `pkg/gameui`, `Label` and `Button` drew a single line and sized text with a hardcoded `0.6 × fontSize` per-rune estimate (`approxTextSize`) instead of measuring real text, and `*.screen.yaml` had no `wrap`, `overrun`, or `maxLines` fields for `CheckScreen` and `game check` to validate localized multi-line UI.

## Decision

1. **Shared UAX #14 line-breaking and overrun engine in `pkg/text`**:
   - `pkg/text` adds the maintainer-approved pure-Go dependency `github.com/go-text/typesetting` (`v0.3.5`), importing only `github.com/go-text/typesetting/segmenter` to keep WebAssembly binary impact minimal.
   - `LayoutLines` and `segmentRunes` run UAX #14 line breaking through `segmenter.Segmenter`, enforce CJK kinsoku (`LineBreakStrict` using UAX #14 default `CJ -> NS`, and `LineBreakNormal` relaxing conditional Japanese starters while keeping closing/opening punctuation prohibited), handle soft hyphens (`U+00AD` hidden unless broken after, rendering as `-`) and NBSP (`U+00A0`), and subdivide continuous Thai, Lao, Khmer, and Myanmar `SA` runs (which `segmenter` v0.3.5 maps to `LB_AL`/`LB_CM` without a bundled dictionary) along orthographic syllable boundaries so leading vowels (`เ แ โ ใ ไ`), combining marks, and subscript stacks never split.
   - `Options`, `SDFOptions`, `PlatformStyle`, and `RichOptions` all share `Wrap` (`WrapDefault`, `WrapNone`, `WrapWord`, `WrapWordSmart`, `WrapArbitrary`), `LineBreak`, `Overrun` (`OverrunNone`, `OverrunClip`, `OverrunEllipsis`, `OverrunWordEllipsis`), `MaxLines`, and `Direction`. Bitmap and SDF fonts append `…` when the font provides `U+2026` and fall back to `...` otherwise; platform text uses `…`. RTL lines truncate in logical order and then reorder visually (`l10n.VisualOrder` / `reorderRichLine`, building on [rich-text-graphemes-rtl](../../implemented/feature/2026-11-29-rich-text-graphemes-rtl.md)) so the ellipsis appears at the visual left edge.
   - `Font.layoutIntoCache` keeps its zero-allocation `\n`-splitting fast path when `MaxWidth <= 0`, `MaxLines <= 0`, `Overrun == OverrunNone`, and LTR/ASCII text has no soft hyphens.
2. **Measured multi-line `Label` and `Button` in `pkg/gameui`**:
   - `approxTextSize` is removed. `Root.Draw` passes `*core.Drawing` into layout so widgets measure real text via `d.MeasureText` / `d.TextMetrics` (or a custom `Theme.TextMeasurer` such as `BitmapFontMeasurer`, `SDFFontMeasurer`, or `DrawingTextMeasurer`), falling back to `MeasureScreenText` only when laid out headlessly without a drawing.
   - `Root` caches measurements in a bounded `textMeasureCache` keyed by `(text, font, quantized maxWidth, wrap, overrun, maxLines)` and active measurement source identity.
   - `Label` and `Button` add `Wrap`, `Overrun`, and `MaxLines` (`WrapDefault` preserves single-line behavior on widgets). `Panel` and `VBox` measure width-constrained children (`widthMeasurable`) so wrapped labels and buttons automatically grow vertically to fit their wrapped lines.
3. **Screen YAML format and `assetcheck` warnings vs errors**:
   - `ScreenNodeDoc` and `ScreenNodeOverride` add optional `wrap` (`none`, `word`, `word_smart`, `arbitrary`), `overrun` (`clip`, `ellipsis`, `word_ellipsis`), and `maxLines` (`>= 0`) on `label` and `button` nodes, reflected in `website/public/schemas/screen.v1.json` and `screen.v2.json`.
   - `CheckScreen` honors `Theme.TextMeasurer`, lays out wrapped nodes with `text.LayoutLines`, and distinguishes `IssueTextOverrun` (`SeverityWarning`) when localized text is cut by an explicit `overrun` policy from `IssueTextOverflow` (`SeverityError`) when text overflows without `overrun` or exceeds a fixed `height`.
   - `assetcheck.Report` adds `Warnings []Problem` (sorted and compacted alongside `Problems`, without failing `Report.OK()`); `game check` and `editorcmd -check` print warnings to stderr without failing exit status.

## Alternatives considered

- **Hand-writing UAX #14 tables inside `pkg/text`**: rejected because UAX #14 has dozens of interacting pair/context rules and emoji/regional-indicator edge cases; `github.com/go-text/typesetting/segmenter` is pure Go, verified against Unicode's `LineBreakTest.txt`, and shared with #1420.
- **Bundling a full Thai/Khmer/Myanmar word dictionary inside `pkg/text`**: rejected because embedded dictionary tables inflate WebAssembly bundle sizes (tracked by Cave Run's WASM budget); orthographic syllable segmentation keeps leading vowels, tone marks, and coeng/virama stacks intact with negligible code size while still honoring U+200B word breaks.
- **Reporting `overrun` cuts as `assetcheck.Report.Problems` with a `"warning:"` prefix**: rejected because `Report.Problems` fails `game check` and CI; separating `Report.Warnings` lets teams intentionally use `overrun: ellipsis` on narrow layouts while still surfacing locale truncation warnings.

## Consequences

- **Benefits**: Consistent Unicode line breaking, CJK kinsoku, Thai/SEA wrapping, ellipsis (including RTL), and `MaxLines` across every text path and `gameui` widget; real measured label sizing with frame-to-frame caching; first-class multi-line screen nodes checked across all locales by `game check` with clear warning vs error semantics.
- **Costs**: Adds `github.com/go-text/typesetting` (`v0.3.5`, `segmenter` + `internal/unicodedata`) to the root module; changes `text.Overrun`'s zero value to `OverrunNone` (`OverrunClip` moves from 0 to 1, preserving all named constants and distinguishing unset from explicit clip); `screen.v1.json` and `screen.v2.json` gain 3 optional fields on `ScreenNodeDoc` / `ScreenNodeOverride`.
