### Added

- `game/gameui`: `Theme.Styles` styles buttons, labels and panels per state with flat, nine-slice image and line `StyleBox` frames, named variations picked by a widget's `Variation`, and `Panel.Theme` for a subtree (#1422).
- `game/resource`: theme files hold `styleBoxes`, per-state `types` and `variations`, which `Theme.Apply` and `Theme.ApplyWithImages` turn into `gameui.Theme.Styles` (#1422).
