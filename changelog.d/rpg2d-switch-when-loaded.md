### Changed

- `template/rpg2d`: entering the field registers the town scene on an `assets.Group` with `AddScene` and switches with `scene.Manager.SwitchWhenLoaded`, showing `assets.LoadingScreen` while the scene and its dependencies load in the background (#1361).
