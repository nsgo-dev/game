### Added

- `game/pkg/gameui`: add `Dropdown` and `MenuButton` widgets, `Layers.OpenMenu` (`MenuAt`, `MenuAtPoint`, `MenuSheet`, `PlaceMenuSheet`, `PlaceSubmenu`), `MenuItem` icons, `TextKey`, `CheckBox`/`CheckRadio` indicators, `Menu.TypeAhead`, nested submenus, widget `OnContextMenu` / `Root.SetContextMenu` (desktop right-click, touch long-press, and keyboard `ContextMenu`/`Shift+F10`), and opt-in desktop `SettingsMenuConfig.UseDropdowns` (#1414).

### Changed

- `game/pkg/gameui`: `MenuItem`, `Custom`, and `ImageProgress` are no longer comparable because they now carry `Icon` (`core.ImageSource`) and `OnContextMenu` (`func(core.Point)`) fields (#1414).
