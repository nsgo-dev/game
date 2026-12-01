# Agent Note: project title-bar policy

Status: implemented

## Problem

Game projects had no declarative title-bar policy, so desktop games showed a system title bar and gameui screens could overlap hidden-window controls.

## Decision

`window.titleBar` accepts `hidden` (the default) or `system` and is editable in the editor's Project Settings panel (`SetProjectWindowTitleBar`). Project runtime helpers expose `File.TitleBar()` for `nsgo.WindowTitleBar`. `BuiltScreen` tracks platform `safeArea` and desktop `titleBar` separately (`ScreenBuildOptions.TitleBar`, `BuiltScreen.SetTitleBar`), applying `max(safeArea.Top, titleBar.Top)` so top HUD nodes stay below desktop controls without skewing horizontally centered menus or bottom corners, and clearing cleanly when full screen reports zero edges. `CheckScreen` checks desktop reference sizes with macOS- and Windows-style controls (`DesktopTitleBarDevicesFor`) and reports `IssueTitleBarOverlap` when a non-backdrop widget overlaps window controls. `TitleBarDragRegion(cx)` mounts a reactive `Desktop.WindowDrag` strip between controls only while `desktop.TitleBar(cx).Top > 0`. The game module consumes NSGo's WindowTitleBar API (nsgo-dev/nsgo#2853).

The templates do not call `Project.TitleBar()` in this change. CI's `templates` job builds each template against the game version its `go.mod.tmpl` pins, and that version has no `File.TitleBar`, so a template calling it fails to build (`Project.TitleBar undefined (type *project.File has no field or method TitleBar)` in every template job). As docs/en/templates.md says, a template that needs API not yet published bumps its pin once the API is on `main`: a follow-up pins the templates to the game commit that carries this change and adds `nsgo.WindowTitleBar(Project.TitleBar(), 0)` to each template's `main.go`.

## Consequences

A game whose `main.go` passes `Project.TitleBar()` opens with a hidden title bar by default and can restore the system bar with `titleBar: system`; new projects get that line when the templates' pins move. Canvas screens keep HUD and menu widgets below desktop controls via `SetTitleBar(desktop.TitleBar(cx))`, validate against macOS- and Windows-style controls in `CheckScreen`, and keep the top strip draggable with `TitleBarDragRegion(cx)`.

## Alternatives considered

Hard-coding title-bar behavior in every template was rejected because it would not allow projects to restore the system bar or keep screen layout consistent.

Merging `titleBar.Left` and `titleBar.Right` directly into `ScreenCanvas.SafeArea` was rejected because `SafeArea` insets the entire screen height, which would shift horizontally centered menus off-center (by up to 69 pt on Windows) and add wide dead margins to bottom corners; insetting by `titleBar.Top` keeps every `safeArea: true` node strictly below both control corners while `CheckScreen` catches any node that opts out of safe area and overlaps the control rects.

Pinning the templates to an unpublished game commit inside this change was rejected: the pin has to name a commit on `main`, which this change only becomes after it merges.
