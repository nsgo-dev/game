### Fixed

- `game/input`: `GestureRecognizer.Pan` adds up every two-finger move between two `Update` calls instead of keeping only the last one, and returns a zero delta while the fingers rest instead of repeating the last movement on every step, which made a camera driven by it keep drifting (#1492).
- `game/l10n`: `PseudoLocale` copies `{name}` placeholders and escaped braces unchanged instead of accenting the vowels inside them, so pseudolocalized strings still substitute their parameters (#1423).
- `game/l10n`: `FormatNumber` writes a decimal comma for Spanish, Italian, Dutch, Portuguese and Turkish, matches locales such as `de-DE` and `pt_BR` by their language, and writes NaN and infinities as `NaN`, `∞` and `-∞` instead of grouping their letters; `FormatDuration` writes a negative duration with one leading minus sign (#1424).
- `game/l10n`: `ReadingOrder` returns nil for a count that is not positive instead of panicking.

### Removed

- `game/l10n`: `MirrorRect`, which duplicated `MirrorX` with its arguments in a different order; use `MirrorX(x, width, containerWidth, l10n.DirRTL)` (#1426).
