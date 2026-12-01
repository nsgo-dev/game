# Agent Note: Asset delivery presets

Status: implemented

## Problem

Export presets had no declarative mapping from asset groups to the main package, named subpackages or remote delivery, no per-preset package caps, no `game release` layout or subpackage declaration wiring, and no runtime `assets.Manager` hook to load or pre-download platform subpackages.

## Decision

Asset delivery spans four layers so one `game.yaml` serves web, native, and mini-program presets:

1. **Schema and validation (`pkg/project`)**: `project.Preset.Delivery` stores `Main`, `Subpackages`, `Remote`, and `Caps` (`AssetCaps{Main, Total}`). `AssetCaps.UnmarshalYAML` accepts both integer byte counts (`4194304`) and byte-size strings (`4MiB`, `30MiB`, `512KiB`, `4MB`, `1024B`) while refusing unknown keys, duplicate keys, negative values, and unknown units; `Encode` writes canonical integer bytes so round trips are stable. `validateAssetDelivery` and `AssetDelivery.Validate` reject empty or duplicate groups, subpackage names that are `"main"` or contain path separators, spaces, or control characters, and negative caps.
2. **Deterministic layout and cap checks (`pkg/tooling/assets`)**: `MeasureDir` scans `resources/` into named top-level group folders plus loose main files; `Layout` / `LayoutForPlatform` / `LayoutWithOptions` map unmentioned groups to `main`, keep subpackages split on platforms with subpackages (`SupportsSubpackages` — currently `miniprogram` targets) and collapse subpackages into `main` on web and native targets, and keep `remote` files separate in `RemoteBytes` so they do not count toward packaged `TotalBytes` or `AssetCaps.Total`. `CapExceededError` and `Report.Format` list the largest files per package (`Package.LargestFiles`, sorted descending by size then ascending by path). `ApplyLayout` moves subpackage assets to `subpackages/<name>/resources/`, updates `game.json` or `app.json` with deterministic sorted `subPackages` entries (preserving NSGo's `nsgo-app`), removes `remote` files into a content-hashed remote directory with canonical `remote.yaml` (reusing `pkg/assets`), and re-checks caps against the built on-disk packages.
3. **Release integration (`internal/releaseplan`, `internal/gamecli`)**: `game release` parses and validates preset `delivery` settings, runs pre-build layout and cap checks against `resources/` before invoking `nsgo build`, prints delivery summaries in `-dry-run`, and runs `releaseplan.ApplyDeliveries` after `nsgo build` to lay out built target directories and enforce caps against real built outputs.
4. **Runtime subpackage loading (`pkg/assets`)**: `WithSubpackages(SubpackageOptions{Host, Subpackages, ProgressWeight})` maps groups to subpackages loaded through `SubpackageHost` (`LoadSubpackage` and `PreDownloadSubpackage`, matching WeChat's `wx.loadSubpackage` and `wx.preDownloadSubpackage` seams ahead of upstream `nsgo-dev/nsgo#2671`). `Manager.LoadGroup` loads an unloaded subpackage before reading group assets, folds `SubpackageProgress` into `Group.Progress()`, deduplicates concurrent loads of groups in the same subpackage (cancelling the host context only when the last waiter releases), and caches loaded subpackages. `Manager.Prefetch(group)` forwards to `PreDownloadSubpackage` off the engine goroutine. When `Host == nil`, all mappings collapse to the main package so `LoadGroup` reads assets directly and `Prefetch` is a no-op.

## Alternatives considered

- **Inferring placement from directory names alone**: rejected because it couples package layout to source organization and cannot express different layouts or caps per export preset.
- **Counting `remote` files toward `AssetCaps.Total`**: rejected (and corrected in `pkg/tooling/assets.Layout`) because remote CDN assets ship outside mini-game packages; counting them toward the 30 MiB package cap would prevent offloading large audio or cutscenes to a remote origin.
- **Blocking `#1735` on YAML asset groups (`#1630`) or upstream mini-game targets (`nsgo-dev/nsgo#2671`)**: rejected because measuring top-level `resources/<group>/` directories, updating existing `app.json`/`game.json` subpackage manifests, and exposing the `SubpackageHost` interface deliver the full build-time and runtime contract now while leaving clean integration points when `#1630` and `nsgo#2671` land.

## Consequences

- **Benefits**: Projects define one `delivery` section per preset, catch unknown groups and cap violations with largest-file reports before and after `nsgo build`, produce deterministic `app.json`/`game.json` and `remote.yaml` outputs, and run the same `Manager.LoadGroup` / `Manager.Prefetch` code across mini-program, web, and native targets.
- **Costs and known limits**: Until `#1630` (`assets/groups.yaml`) lands, `game release` derives group membership from top-level subdirectories under `resources/`; once `#1630` lands, `MeasureDir` can be paired with the YAML groups loader. Live mini-game host wiring for `SubpackageHost` awaits `nsgo-dev/nsgo#2671`.
