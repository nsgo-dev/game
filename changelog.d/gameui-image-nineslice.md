### Added

- `game/importsettings`, `game/tooling/atlaspack`, `game/tooling/assetbuild`: add `image.nineSlice` insets (`left`, `top`, `right`, `bottom`) to `*.import.yaml` sidecars with unknown-field, negative, and overlap validation (with line and fix), packing untrimmed nine-slice frames into `meta.slices` so `sprite.LoadAtlas` loads them into `Atlas.Slices` identically to Aseprite exports (#1340).
- `game/gameui`, `game/tooling/assetcheck`: add `NineSlice.TileCenter`, the `image` screen node (`scale: simple | nine_slice | tile`), `gameui.Image`, `ScreenBuildOptions.SpriteInsets`, updated `import.v1.json` and `screen.v1.json` schemas, and a `game check` rule reporting `nine_slice` on a frame or PNG with no nine-slice insets (#1340).
