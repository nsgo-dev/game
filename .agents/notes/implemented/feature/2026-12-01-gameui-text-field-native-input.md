# Agent Note: Game UI themed text fields, native input bridge, and gamepad on-screen keyboard

Status: implemented

## Problem

`pkg/gameui` had portable rune normalization (`NormalizeTextInput`, see [portable text input validation](2026-11-29-gameui-text-input-validation.md)) but no text entry widget. Mounting a visible native `core.Input` via `AnchorOverlay` sat outside `gameui.Root`, breaking `SpatialNavigator` focus, `Viewport` scaling, canvas theming, and `*.screen.yaml` declarations, while lacking a gamepad on-screen keyboard and automatic avoidance of mobile/web software keyboards.

## Decision

`TextField` and `TextArea` draw themed text controls inside the `gameui` canvas while delegating platform text entry, IME composition, system keyboard hints, clipboard, and touch edit menus to a single hidden native `core.Input` mounted by `Root.AttachInput(cx)`. Gamepad-only text entry without a hardware keyboard opens `OnScreenKeyboard` on a modal `gameui.Grid` layer (built on [deterministic grid layout](2026-11-29-gameui-grid-layout.md)) with input blocking and focus restoration, and `*.screen.yaml` ([screen files](2026-11-25-gameui-screen-files-yaml.md)) adds the `text_field` node type.

### Native input bridge and keyboard avoidance

- `Root.AttachInput(cx)` returns an absolute `PointerEventsNone` overlay containing a `core.Dynamic` that mounts a transparent `core.Input` (`Opacity: 0`, `HideCaret: true`, `AutoFocus: true`, `PasteBehavior: core.PasteReport`) only while a `TextField` or `TextArea` holds focus and `OnScreenKeyboard` is closed.
- Mounting on demand per focused field lets static native properties (`Masked`, `Multiline`, `SubmitBehavior`, `TestID`) match the focused widget without leaving stray Tab stops when no field is focused.
- Filtering (`TextFilter`) and `MaxLength` are enforced in runes on `OnChange` and `OnPaste` rather than via `core.Input.MaxLength` (which counts UTF-16 units and would truncate before filtering strips disallowed characters). Controlled `Value` snaps the native input back when characters are rejected.
- `core.Composition` updates from `OnCompositionChange` are spliced into the rendered text at the caret and underlined on the canvas.
- A reactive `cx.Effect` watches `cx.Env().KeyboardHeight()`, `SafeArea()`, and `Window()`. When a software keyboard on iOS, Android, or web would overlap the focused field's window bounds, `Root.KeyboardOffset()` shifts both the canvas draw transform (inverting the shift in `Root.mapPoint`) and the hidden `core.Input`'s frame upward, clamped to the top safe area.
- When `Theme.TextMeasurer` is unset and `AttachInput` is mounted, `Root.theme()` uses untracked `cx.MeasureText` so carets, selection highlights, and IME underlines align with native platform font metrics.

### Gamepad on-screen keyboard and modal layer

- When `Root.DeviceTracker` reports a gamepad and no hardware keyboard is present (`Root.HasHardwareKeyboard` returns false, a Steam Deck controller is active, or the host is non-desktop), `NavConfirm` / `Root.Activate()` on a focused `TextField` or `TextArea` opens `OnScreenKeyboard` instead of raising the system keyboard.
- `OnScreenKeyboard` builds a modal `Root` + `SpatialNavigator` with a live preview bar, a `gameui.Grid` key matrix (`OSKLayoutQWERTY`, `OSKLayoutAZERTY` for French locales, `OSKLayoutNumeric` for `KeyboardNumber`), action buttons, and direct W3C gamepad shortcuts (`Root.HandleGamepadButton`: West = Backspace, North = Space, LB/LeftStick = Shift, Start/RB = Done, East = Cancel).
- While open, `Root` routes all pointer, key, and `SpatialNavigator` actions to `OnScreenKeyboard` (blocking controls behind it) and restores focus to the originating text widget on `Close`.

### Screen file format (`*.screen.yaml`)

- Adds `NodeTextField` (`text_field`) with `placeholderKey`, `maxLength`, `keyboard` (`text`, `number`, `email`, `url`, `ascii`), `secret`, and `onSubmit` (callback ID resolved via `ScreenBuildOptions.OnSubmit`), alongside `focusOrder`, `padding`, `fontSize`, `textColor`, `background`, and `cornerRadius`.
- Unknown or cross-node fields continue to be refused by `ValidateScreen`; `CheckScreen` checks `placeholderKey` presence, overflow, and contrast against `Theme.Track`; `BuiltScreen.CanvasNodes` exposes `core.RoleTextField`; `pkg/tooling/refs` scans `placeholderKey` as `FieldTextKey`; `website/public/schemas/screen.v1.json` is regenerated via `tools/gameschema`.

## Alternatives considered

- **Render a visible native `core.Input` over the canvas (via `AnchorOverlay`)**: simplifies caret/selection drawing, but breaks canvas theming, `Viewport` scaling, `SpatialNavigator` focus rings, and declarative `*.screen.yaml` composition.
- **Pure-canvas keyboard handling without a native `core.Input`**: avoids native view synchronization, but cannot drive OS IME candidate windows (CJK composition), mobile software keyboard types, or platform touch edit menus.
- **Set `core.Input.MaxLength` directly on the backing input**: enforces limits inside the native widget, but counts UTF-16 code units rather than Unicode runes and truncates pasted strings before `TextFilter` strips disallowed characters.

## Consequences

- **Benefits**: games get themed single-line and multi-line text entry with CJK IME composition, clipboard/edit-menu support, undo/redo, automatic mobile/web keyboard avoidance, gamepad on-screen keyboard support, and declarative `*.screen.yaml` nodes under one `gameui.Root`.
- **Costs**: callers using `TextField` or `TextArea` must include `root.AttachInput(cx)` (or `built.AttachInput(cx)`) in their view tree to enable native IME, system keyboards, and clipboard; `OnScreenKeyboard` currently covers Latin QWERTY/AZERTY and numeric layouts rather than full CJK virtual input.

## Verification

- `go tool nsgo test ./pkg/gameui` exercises typing, Japanese IME composition (`app.Compose` / `app.Commit`), rune `MaxLength`, `TextFilter`, `OnSubmit`, `Paste`, `OpenEditMenu`/`ChooseEditAction`, `mod+z`/`mod+shift+z` undo/redo, `Secret` masking/copy blocking, `TextArea` multiline sharing, keyboard avoidance across simulated iOS/Android/web/desktop environments, gamepad-only OSK entry with focus restoration, locale layouts, `Grid` layout, and `text_field` screen validation/build/a11y.
- `go tool nsgo test -target macos -screenshots docs/screenshots -run TestNameEntryScreenWithAndWithoutOSK ./pkg/gameui` captures and verifies macOS renders of the name entry screen with and without `OnScreenKeyboard`.
- `go tool nsgo test ./pkg/tooling/refs ./pkg/tooling/assetcheck ./tools/gameschema ./pkg/editor`, `go run ./tools/gameschema -check`, `go run ./tools/changelog check`, `go tool nsgo check`, and `bun run verify-notes` verify cross-package integration and schema/note invariants.
