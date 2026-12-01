### Added

- `game`: projects can set `window.titleBar` to `hidden` (the default) or `system` (editable in the editor's Project Settings); `main.go` passes it to NSGo with `nsgo.WindowTitleBar(Project.TitleBar(), 0)`, `gameui.BuiltScreen.SetTitleBar` / `ScreenBuildOptions.TitleBar` and `gameui.CheckScreen` keep canvas HUD and menus clear of desktop window controls, and `gameui.TitleBarDragRegion` keeps the top strip draggable (#2740).
