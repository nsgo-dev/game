### Added

- `game/pkg/text`: Unicode UAX #14 line breaking backed by `github.com/go-text/typesetting/segmenter` with CJK kinsoku (`LineBreakStrict` / `LineBreakNormal`), soft hyphens (`U+00AD`), non-breaking spaces (`U+00A0`), Southeast Asian (Thai, Lao, Khmer, Myanmar) syllable breaking, `Wrap` modes (`WrapNone`, `WrapWord`, `WrapWordSmart`, `WrapArbitrary`), `Overrun` (`OverrunClip`, `OverrunEllipsis`, `OverrunWordEllipsis` with font `…` or `...` fallback), `MaxLines`, and RTL visual ordering shared across bitmap, SDF, rich, and platform layouts (#1419).
- `game/pkg/gameui`: multi-line `Wrap`, `Overrun`, and `MaxLines` on `Label`, `Button`, `TextDrawParams`, and `*.screen.yaml` (`wrap`, `overrun`, `maxLines` with JSON Schema updates), plus `BitmapFontMeasurer`, `SDFFontMeasurer`, and `DrawingTextMeasurer` (#1419).
- `game/pkg/tooling/assetcheck`: `Report.Warnings` so `game check` reports localized screen text cut by `overrun` as a warning (`IssueTextOverrun`) while continuing to fail on overflow without `overrun` (`IssueTextOverflow`) (#1419).

### Changed

- `game/pkg/text`: made `OverrunNone` the zero value of `Overrun` (shifting `OverrunClip`, `OverrunEllipsis`, and `OverrunWordEllipsis`) so default layout options leave text uncut until an explicit overrun policy is chosen (#1419).
- `game/pkg/gameui`: replaced the `0.6 × fontSize` per-rune width estimate with measured text via `core.Drawing.MeasureText` / `Theme.TextMeasurer`, cached on `Root` per string, font, width, and wrapping/overrun options (#1419).
