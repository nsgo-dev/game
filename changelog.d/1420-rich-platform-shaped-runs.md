### Fixed

- `text`: platform rich text (`LayoutRichPlatform`, `DrawRichPlatform`, `Typewriter.DrawPlatform`) hands the platform whole runs of one font and bidi level in logical order, so Arabic joins and no longer draws reversed, Hebrew mixed with numbers and Latin reads in order, `[wave]` and other per-glyph effects keep Devanagari syllables and emoji sequences whole and Arabic letters joined, and the typewriter reveals right-to-left lines from the right (#1420).

### Added

- `text`: `RichPlacement.Text` holds the grapheme cluster a platform placement draws (one rune for bitmap and SDF placements) (#1420).
- `l10n`: `BidiLevels` returns each rune's resolved embedding level and `ReorderLevels` puts runs of uniform level in visual order, for renderers that shape runs themselves (#1420).
