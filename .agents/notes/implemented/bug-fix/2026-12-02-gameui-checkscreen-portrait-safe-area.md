# Agent Note: gameui CheckScreen portrait profiles and safe-area bounds check

Status: implemented

## Problem

`gameui.CheckScreen` only laid screens out on the four landscape profiles from `ReferenceDevices()` (Phone 19.5:9, Tablet 4:3, Desktop 16:9, Ultrawide 21:9) and never checked whether a visible node's laid-out bounds stayed inside the viewport's safe area. A web game shipped with wide menus (506 pt on a 390 pt upright phone) that passed `CheckScreen` yet clipped off-screen in portrait mobile browsers (#2962).

## Decision

1. **Separate portrait profile helper (`PortraitReferenceDevices` / `PortraitReferenceDevicesFor`):** Add two 9:19.5 portrait phone profiles scaled from `short := min(designW, designH)` (`scale := short / 360`):
   - `phone-portrait` (`Phone 9:19.5 (portrait)`): `short × short*19.5/9` with `SafeArea{Top: 44*scale, Bottom: 34*scale}` (notch/status bar + home indicator).
   - `phone-portrait-browser` (`Phone 9:19.5 (mobile browser)`): `short × short*19.5/9` with `SafeArea{Top: 92*scale, Bottom: 68*scale}` (top address bar + bottom browser toolbar).
   `ReferenceDevices()` and `ReferenceDevicesFor()` keep returning the four landscape profiles in their original order so index-based callers and the editor's four-up `HUDLayoutFrames` artboard remain intact.
2. **Screen orientation opt-out (`ScreenDoc.Orientation` and `ScreenCheckOptions.Orientation`):** Add optional `orientation` (`any`, `landscape`, `portrait`) to `*.screen.yaml` (both v1 and v2 schemas, defaulting to `any` when omitted) and an optional override on `ScreenCheckOptions.Orientation`. When `ScreenCheckOptions.Devices` is empty, `CheckScreen` selects landscape + portrait profiles for `any`, landscape only for `landscape`, and portrait only (skipping desktop hidden title-bar checks) for `portrait`.
3. **Per-device `IssueOutsideSafeArea` (`outside_safe_area`):** During the base-scale layout pass (`th.TextScale`), `CheckScreen` checks each visible node's laid-out `Bounds()` against the device's safe-area rectangle with a `0.5 pt` rounding tolerance, guarding non-finite/degenerate device dimensions, insets, and zero-size boxes. It skips `controller_reconnect`, pass-through grouping `container` nodes (`isPassThroughContainer`, shared with `makeAnchoredItem`), and full-bleed `anchor: fill` nodes with `!KeepInSafeArea()`. When an ancestor container/box is already flagged on a device, its descendants are not redundantly reported on that device. When locales are provided, a violation present across all locales is reported once per `(node, device)` with empty `Locale`; a violation triggered only by specific locale(s) carries that `Locale`.

## Alternatives considered

1. **Appending portrait profiles directly to `ReferenceDevices()` / `ReferenceDevicesFor()`:** Simpler single list, but breaks callers that index `ReferenceDevices()[2]` for Desktop and the editor's 4-slot `HUDLayoutFrames` layout matching `design/editor/HUDLayout.dc.html`. Adding `PortraitReferenceDevicesFor` mirrors `DesktopTitleBarDevicesFor` while `CheckScreen` combines both by default.
2. **Opt-in `ScreenCheckOptions.Portrait bool` instead of checking portrait by default:** Zero-value Go booleans would leave default `CheckScreen` and `game check` blind to portrait overflow unless every caller opted in, defeating the guarantee that a passing `CheckScreen` fits upright phones and mobile browsers. Defaulting `orientation` to `any` and letting landscape-only screens declare `orientation: landscape` catches portrait bugs by default while preserving a clean opt-out.
3. **Aggregating all failing devices into one `IssueOutsideSafeArea` per node:** Matches `IssueTitleBarOverlap`, but hides per-device overshoot magnitudes (for example, a node clearing the 44 pt native notch yet colliding with the 92 pt mobile-browser toolbar). Emitting one `ScreenIssue` per `(node, device)` reports exact edge overshoots for each failing profile.

## Consequences

- `CheckScreen`, `game check`, and the editor's `HUDProblems` catch menus wider than portrait phones and non-backdrop widgets entering notch/home-indicator/browser-toolbar insets by default.
- Existing landscape-only screens that intentionally exceed portrait width can declare `orientation: landscape` (or pass `ScreenCheckOptions{Orientation: ScreenOrientationLandscape}`) to keep passing.
- `website/public/schemas/screen.v1.json` and `screen.v2.json` include the optional `orientation` enum property.
