### Fixed

- `game/gametest`: `AnalyzePhotosensitivity` counts a flash as a pair of opposing changes in relative luminance decoded from sRGB, so a 2 or 3 Hz strobe passes and a fade counts as one change, and it keeps reporting stripe patterns after the first flash failure instead of stopping (#1775).
