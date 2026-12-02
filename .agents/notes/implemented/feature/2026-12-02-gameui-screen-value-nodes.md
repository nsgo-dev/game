# Agent Note: Game UI progress bar, slider, and toggle nodes in screen files

Status: implemented

## Problem

`gameui` already shipped `ProgressBar`, `Slider`, and `Toggle` widgets in Go, but `*.screen.yaml` documents (see [screen files](2026-11-25-gameui-screen-files-yaml.md)) could not declare any of them. Games had to author placeholder buttons in YAML and swap in Go sliders/toggles after `BuildScreen`, losing `focusOrder` wiring, HUD layout editor preview, and `game check` validation for HUD meters and options screens (`nsgo-dev/game#1344`).

## Decision

Add `progress_bar`, `slider`, and `toggle` (`NodeProgressBar`, `NodeSlider`, `NodeToggle`) directly to `ScreenNodeDoc`, `ValidateScreen`, `BuildScreen`, `CheckScreen`, `tools/gameschema` (`screen.v1.json`), and the editor HUD layout preview, reusing the existing `ProgressBar`, `Slider`, and `Toggle` widgets with zero `init()` functions.

### Format, validation, and schema

- **New node types and fields**:
  - `progress_bar`: supports `min`, `max`, `value`, `background` (track color), `fillColor`, optional `textKey`, and text styling (`fontSize`, `textColor`, text effects).
  - `slider`: supports `textKey`, `min`, `max`, `step`, `value`, `background`, `focusOrder`, `touchHitSize`, and text styling.
  - `toggle`: supports `textKey`, `style` (`checkbox` default or `switch`, parsed by `ParseToggleStyle`), `checked`, optional radio `group`, `background`, `focusOrder`, `touchHitSize`, and text styling.
- **Strict per-node-type and range validation** (extending [per-node-type field validation](../bug-fix/2026-11-28-gameui-deviceclasses-and-node-fields.md)):
  - `ValidateScreen` refuses unsupported fields on wrong node types, non-finite numbers, negative `step`, invalid bounds (`min >= max` whenever `min != 0 || max != 0`), out-of-range `value` against the effective `[min, max]` (default `[0, 1]` when both are 0), unknown `style`, invalid `fillColor`, malformed `group`, and duplicate `checked: true` toggles within the same radio `group`.
  - `checkPlainScreenNode` additionally walks the decoded `yaml.Node` tree to reject explicit zero-valued wrong-type keys (such as `min: 0`, `step: 0`, `value: 0`, `checked: false` on unsupported types) and explicit `min: 0` with `max: 0` with exact YAML line/column and actionable fix hints (`*loaderr.Error`).
- **Schema and round-trip**: `ScreenNodeDoc` and `ScreenNodeOverride` tags and doc comments drive `website/public/schemas/screen.v1.json` and `screen.v2.json` through `tools/gameschema`, keeping canonical 2-space YAML output deterministic and lossless on round-trip.
- **Screen fragment composition (v2)**: `ScreenNodeOverride` supports `min`, `max`, `step`, `value`, `fillColor`, `style`, `checked`, and `group` with full per-node-type and range validation in `ResolveScreen`. Fragment-internal toggle `group` names are prefixed with `<instanceID>/` before applying overrides so repeated instances of a fragment containing a radio group stay isolated while explicit `group` overrides can join separate instances into one caller-scoped radio group.

### Runtime bindings, focus order, radio groups, and checks

- **Widget parity**: `Slider` and `Toggle` gain `FocusOrder`, `TouchHitSize` (with `HitBounds` and custom hit testing matching `Button`), `TextColor`, and `Background`; `ProgressBar` gains `TextColor`.
- **Bindings and state helpers**: `ScreenBuildOptions` adds `OnChange map[string]func(float32)` (for `slider`) and `OnToggle map[string]func(bool)` (for `toggle`). `*BuiltScreen` adds `SetValue(id, v) bool` (updates `progress_bar`, `image_progress`, and `slider` clamped to `[min, max]`, ignoring non-finite values), `Value(id) (float32, bool)`, `SetChecked(id, checked) bool`, and `Checked(id) (bool, bool)`. `SetTextLookup` and `ApplyCatalog` refresh `Label` on `ProgressBar`, `Slider`, and `Toggle`.
- **Focus and navigation**: `isFocusableKind` includes `NodeSlider` and `NodeToggle`, so `focusOrder` orders `button`, `touch_button`, `text_field`, `slider`, and `toggle` together for `Tab`/`Shift+Tab` and `SpatialNavigator` `Up`/`Down` overrides while leaving `Left`/`Right` free for slider stepping on keyboard and gamepad.
- **Radio group contract**: Toggles sharing a non-empty `group` enforce mutual exclusion at runtime. Turning one grouped toggle on turns off any previously checked peer in the same group first (firing the peer's `OnToggle(false)` before the newly selected toggle's `OnToggle(true)`). Interactive click/confirm on an already-checked radio toggle keeps it checked without emitting `false`; programmatic `SetChecked(id, false)` may still clear it explicitly.
- **`CheckScreen` (`game check`)**: Applies `IssueTouchAreaTooSmall` when `touchHitSize > 0` on `slider`/`toggle` (matching `button`), `IssueMissingTextKey` and `IssueTextOverflow` (accounting for toggle indicator/gap width and minimum usable slider track width), and `IssueLowContrast` (defaulting `progress_bar` fill to `Theme.Track` when `background` is omitted).

## Alternatives considered

1. **Adding a separate `radio` node type instead of `group` on `toggle`.**
   - *Strongest argument*: A dedicated `radio` node type would visually separate radio buttons from checkboxes/switches in the schema.
   - *Why rejected*: `gameui` already models boolean controls with `Toggle`, and issue #1344 specifically proposed a `group` field on `toggle` so authors can group checkbox or switch toggles without introducing a fourth widget type or duplicating `OnToggle` plumbing.
2. **Changing `ScreenNodeDoc.Min`, `Max`, and `Value` from `float32` to `*float32` to detect explicit zeros in `ValidateScreen`.**
   - *Strongest argument*: Pointer fields would let `ValidateScreen` distinguish omitted `min`/`max`/`value` from explicit zeros without inspecting `yaml.Node`.
   - *Why rejected*: `ScreenNodeDoc.Min`, `Max`, and `Value` are existing exported `float32` fields already used by `image_progress` and external callers; changing their types would be an incompatible API change. Checking explicit zero-valued wrong-type keys and explicit `min: 0` + `max: 0` in `checkPlainScreenNode` keeps full API compatibility while still catching YAML authoring mistakes with exact line numbers.

## Consequences

- **Benefits**: HUD meters and options screens live completely in plain-text, schema-validated `*.screen.yaml` files with full pointer, keyboard, and gamepad support, radio groups, editor HUD layout previews, and `game check` diagnostics.
- **Costs**: `ValidateScreen` now rejects out-of-range `value` and `min >= max` on `image_progress` as well as `progress_bar` and `slider`; screens that previously relied on silent runtime clamping of invalid ranges must declare valid bounds.
