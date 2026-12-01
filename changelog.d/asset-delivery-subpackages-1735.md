### Added

- `pkg/assets`: added `SubpackageHost`, `SubpackageProgress`, `SubpackageOptions`, `WithSubpackages`, `Manager.SubpackageForGroup`, and `Manager.Prefetch` so `Manager.LoadGroup` loads platform subpackages before reading group assets with folded progress, deduplicates concurrent loads, and collapses to the main package on targets without a subpackage host (#1735).
- `pkg/project`: `export.presets[].delivery.caps` now accepts byte-size strings such as `4MiB` and `30MiB` in addition to integer bytes, and validation refuses subpackages named `main` or containing path separators (#1735).
- `pkg/tooling/assets` and `game release`: `game release` now validates preset `delivery` settings, lays out built target packages (`subpackages/<name>/resources/`, deterministic `app.json`/`game.json` `subPackages` entries, content-hashed `remote/` output with `remote.yaml`, and automatic collapse to `main` on web and native targets), and fails with a largest-files-per-package report when `caps.main` or `caps.total` is exceeded (#1735).

### Fixed

- `pkg/tooling/assets`: `Layout` now excludes `remote` files from packaged `TotalBytes` (reporting them separately in `RemoteBytes`) so remote CDN assets do not trip `AssetCaps.Total` (#1735).
