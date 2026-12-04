# Agent Note: Credits and About views

Status: implemented

## Problem

Games could parse and ship credits metadata, but gameui had no reusable Credits or About view. Projects had to build ad hoc attribution screens and could not expose the version, build, or bundled third-party notices through the settings flow.

## Decision

Build Credits and About as ordinary gameui widget trees. A CreditsScreen owns a Scroll body so long license notices remain navigable, and AboutPanel exposes a Credits button and a Back action. SettingsMenu receives an optional About callback and keeps its existing five tabs and footer behavior when it is absent.

## Alternatives considered

A new modal or layer manager would duplicate `gameui.Layers` and make template integration harder. Automatic filesystem reads were rejected because release resources are platform-specific and the build already exposes the notices through `core.ThirdPartyNotices()`.

## Consequences

Projects can wire these views into title and pause menus without adopting a second rendering or input system. Both views fall back to `core.App()` for an empty title, version or build, and accept `core.ThirdPartyNotices()` as plain text so development builds can show an explicit placeholder.

The views size themselves to the bounds they are laid out in and wrap every line, because notice lines (module paths, URLs, license sentences) reach 80 columns and a fixed 560px column clipped them and overflowed phone screens. Notices are one wrapping label per source line inside a `Scroll`; the scroll is the only focusable in its subtree, so NavUp and NavDown page through it with the existing `Scroll.stepFocus` and NavDown at the end reaches Back. Both views set `SpatialNavigator.OnBack`, so gamepad B and Escape routed through `HandleAction(NavBack)` run `OnBack` like the Back button.

The SettingsMenu About button is part of the footer ring that `wireNav` builds, between Reset and Back, so D-pad and stick navigation reach it. Its label is `SettingsText.About`, refreshed by `SetText` with the rest of the footer, instead of a separate config string. The views' own strings live in `CreditsText`; they have no `SetText` because they hold no state worth keeping across a locale change, so a host rebuilds them.

The OS row is shown only when the host passes `AboutPanelConfig.OS`: the panel has no `core.Env` to read `OSVersion()` from, and defaulting it to `runtime.GOOS` repeated the platform row.

This change covers part of #1571. Template wiring, writing `credits.yaml` from `game release` and `game assets`, the support Copy button, assets grouped by license and a heading per notice module remain follow-up work, so the PR does not close the issue.
