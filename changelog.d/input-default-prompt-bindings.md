### Fixed

- Input prompts from `DefaultPromptTable` now show the current binding's glyph when one is available. Explicit prompt overrides still take priority (#1724).

### Added

- `game/gameui`: add binding-aware `prompt` and `action_bar` nodes to screen files, with action validation in `game check`.
- `game/placeholder`: ship a CC0 default input glyph set and pixel-art atlas for keyboard, mouse, touch, and controllers.
