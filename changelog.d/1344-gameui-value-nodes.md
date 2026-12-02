### Added

- `game/pkg/gameui`: screen files (`*.screen.yaml`) now support `progress_bar`, `slider`, and `toggle` nodes (including switch/checkbox `style` and mutually exclusive radio `group`), strict per-node-type and range validation, `ScreenBuildOptions.OnChange`/`OnToggle` bindings, `BuiltScreen.SetValue`/`Value`/`SetChecked`/`Checked` helpers, `focusOrder` participation, and `CheckScreen` touch-area, overflow, contrast, and text-key diagnostics (#1344).
