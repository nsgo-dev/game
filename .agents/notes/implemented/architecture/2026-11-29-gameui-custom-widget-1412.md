# Agent Note: External gameui custom widgets, containers, and screen nodes

Status: implemented

## Problem

The unexported methods of `gameui.Widget` prevented games from adding widgets that participate in layout, focus, pointer capture, directional navigation, and hit testing, or building non-box layouts such as radial menus and hex grids outside `pkg/gameui`. Screen files (`*.screen.yaml`), typed screen bindings (`screenbind`), and `game check` (`CheckScreen` / `assetcheck`) also lacked a way to declare and validate game-registered custom widgets.

## Decision

`CustomWidget` defines the minimal core contract (`Measure` and `Draw`), and `gameui.Custom` adapts it to `Widget` alongside shared layout/focus fields (`Width`, `Height`, `MinWidth`, `MinHeight`, `Flex`, `Align`, `Hidden`, `Disabled`, `FocusOrder`, `Nav`, `Transform`, `OnContextMenu`). `Custom` discovers four optional interfaces on `Impl` by type assertion without widening `Widget`:

- `Focusable` (`Focusable() bool`): overrides focus/hit eligibility (defaults to true when visible, enabled, and `Impl != nil`).
- `PointerHandler` (`OnPointer(ev PointerEvent) bool`): delivers `PointerDown`, `PointerMove`, `PointerUp`, and `PointerCancel` in local points relative to `Custom.Bounds().Origin` (after `Viewport` and `Transform` inversion). Returning `true` on `PointerDown` captures subsequent move, up, and cancel events on `Root`.
- `NavHandler` (`OnNav(a NavAction) bool`): intercepts `NavLeft`, `NavRight`, `NavUp`, `NavDown`, `NavConfirm`, and `NavBack` while focused so custom controls can consume directions or back locally.
- `HitTester` (`HitTest(p core.Point) bool`): refines hit testing inside `Custom.Bounds()` using the same local widget coordinate space.

`CustomContainer` lets external packages build custom multi-child layouts by providing `Children`, `Measure`, `Layout(b core.Bounds, children []Widget)`, `Draw`, `Padding`, `Transform`, and `OnContextMenu`, using `SetWidgetBounds` and `MeasureWidget` / `CustomContainer.MeasureChild`. `Root` and `SpatialNavigator` walk `CustomContainer` as a `Container` so laid-out children participate in drawing, hit testing, and spatial focus navigation.

Screen YAML (`screen.v1.json` / `screen.v2.json`) adds `NodeCustom` (`type: custom`) with required `kind` (and optional `focusOrder`). `BuildScreen` takes `ScreenBuildOptions.Custom map[string]func(node ScreenNodeDoc) CustomWidget`, refuses unregistered kinds with `*loaderr.Error` (unless `IgnoreUnknownCustom` is set for preview/analysis callers), `internal/screenbind` generates `*gameui.Custom` fields, and `CheckScreen` / `assetcheck.Options.Custom` / `editorcmd.Options.Custom` report `IssueUnknownCustomKind` when a custom registry is supplied.

## Alternatives considered

### Export every method on Widget

Making `measure`, `layout`, `draw`, and `setBounds` exported would freeze internal layout and state machinery as public API across every built-in widget. Keeping `Custom` and `CustomContainer` as adapters keeps `Widget` sealed while supporting full interaction.

### Pass canvas coordinates to PointerHandler and HitTester

Passing root canvas coordinates forces custom widgets to store their last `Bounds().Origin` and invert `Transform` themselves before hit testing on the first frame. Translating into local widget bounds inside `Root`/`Custom` matches `Draw`'s local origin convention and works before `Draw` has run once `Layout` sets bounds.

### Allow unregistered custom kinds to silently degrade in BuildScreen

Falling back to an empty placeholder by default would hide typos in `kind` or missing runtime registrations until visually noticed. Requiring `ScreenBuildOptions.Custom[kind]` by default and providing `IgnoreUnknownCustom` for editor preview/checkers catches mismatches early without breaking tooling.

## Consequences

External packages can implement full-featured custom widgets and non-box containers without forking `gameui`, and YAML screens can place and statically check custom controls via `ScreenBuildOptions.Custom`, `screenbind`, and `game check`. `ScreenNodeDoc.Kind` still requires a non-empty valid identifier matching `validPromptAction`.
