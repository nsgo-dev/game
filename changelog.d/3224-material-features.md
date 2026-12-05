### Added

- `game/resource`: material files accept optional `rim` (`amount`, `tint`), `backlight` (`color`, `strength`) and `anisotropy` (`strength`, `rotation`) settings, validated, refused together with `shader`, and merged by local-material hot reload; renderers do not draw them yet (#3224).
