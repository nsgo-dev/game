### Added

- `game/tooling/library`: library index `version: 2` (`https://nsgo.games/schemas/library.v2.json`) adds a `plugins:` list of Go plugins (`library.PluginEntry`: name, module, latest version, engine constraint, description, tags, license, authors, homepage, icon, screenshots and the `manifestSHA256` of their `plugin.yaml`) and optional `authors`, `homepage`, `icon` and `screenshots` on packs; `ParseIndex` still reads version 1 indexes and `EncodeIndex` writes an index back in the version it was read with, and `Index.SearchPlugins` and `Index.FindPlugin` find plugins (#1286).
- `game/cmd/game`: `game library list` also lists the Go plugins an index offers, with the version the project's `go.mod` requires of those `game.yaml` lists; `-kind` leaves them out (#1286).

### Changed

- `game/tooling/library`: `library.IndexVersion` is now `2`, the version a new index states, and `library.IndexMinVersion` (`1`) is the oldest one `ParseIndex` reads (#1286).
