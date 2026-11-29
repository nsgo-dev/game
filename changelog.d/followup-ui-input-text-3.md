### Added

- `game/l10n`: `VisualRuneOrder` returns the logical rune index drawn at each visual position, for layouts that place their own glyphs.

### Fixed

- `game/text`: right-to-left rich text keeps each token's style and reveal index when a line repeats a letter, is reordered when it contains brackets, ZWJ sequences or inline icons, and draws mirrored brackets.
- `game/text`: `Ellipsize` truncates with `OverrunClip` and cuts `OverrunWordEllipsis` at the word boundary instead of behaving like `OverrunEllipsis`.
- `game/text`: SDF text draws the outline set through `SDFOptions.Effects` when `SDFOptions.Outline` is unset.
- `game/l10n`: `ImportCSV` refuses repeated keys, empty keys and repeated or non-canonical locale columns, and `ValidatePlaceholders` also refuses placeholders the source does not have.
