### Changed

- `templates`: new projects pass `window.titleBar` to NSGo with `nsgo.WindowTitleBar(Project.TitleBar(), 0)`, so desktop games open with a hidden title bar unless `game.yaml` sets `titleBar: system`; every template now pins the game layer that carries `project.File.TitleBar` (#2740).
