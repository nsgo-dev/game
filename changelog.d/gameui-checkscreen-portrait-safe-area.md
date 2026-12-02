### Added

- `game/pkg/gameui`: add `PortraitReferenceDevices` and `PortraitReferenceDevicesFor` (9:19.5 portrait phone with top notch and bottom home-indicator insets, plus a mobile-browser variant with top and bottom toolbar insets), `IssueOutsideSafeArea` (`outside_safe_area`) reporting per device when a visible node's laid-out bounds extend outside the viewport's safe area, and optional `ScreenDoc.Orientation` (`any`, `landscape`, `portrait`) with `ScreenCheckOptions.Orientation` override (#2962).

### Changed

- `game/pkg/gameui`: `CheckScreen` (and `game check` / editor `HUDProblems`) now checks both landscape and portrait reference profiles by default and flags visible nodes extending outside the safe area, while skipping full-bleed `anchor: fill` backdrops with `safeArea: false` and pass-through grouping containers; landscape-only screens keep passing by declaring `orientation: landscape` (#2962).
