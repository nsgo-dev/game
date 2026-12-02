### Fixed

- `gameui`: `CheckScreen` expands localization `{placeholder}` tokens, CLDR plural forms, inline ICU `plural`/`select` blocks, styled placeholders, and `{@key}` references using `ScreenCheckOptions.Samples` (or `ScreenCheckOptions.PlaceholderSample` / `DefaultPlaceholderSample`) before measuring text width, preventing false overflows from long placeholder names and catching overflows from filled sample text while naming the expanded placeholders in `text_overflow` diagnostics (#2937).
