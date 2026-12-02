# Agent Note: Integrate per-language asset catalogs with assets.Manager, game.yaml, game check, game mv, and visualnovel template

Status: implemented

## Problem

`pkg/l10n` already shipped `AssetCatalog`, `AffectedGroups`, `CheckMissing`, `OnReload`, `WatchLocale`, and the versioned YAML `AssetManifest` format, but nothing outside `pkg/l10n` called them:

- `pkg/assets.Manager` had no way to resolve logical asset names for the active locale or selectively reload affected groups when the locale switched, forcing every game to write its own reload glue.
- `game.yaml` had no place to declare localized asset manifests, so `game check` ignored broken variant paths and missing per-locale coverage.
- `pkg/tooling/refs` knew string tables (`KindStringTable`) but not asset manifests, so `game mv` left manifest paths stale and `game index` did not track them.
- No project template exercised per-language assets.

## Decision

Wire per-language asset catalogs end-to-end across runtime loading, project configuration, static checks, reference rewriting, and the visual novel template while keeping `pkg/assets` free of a direct `pkg/l10n` dependency:

- **Decoupled `assets.LocaleCatalog` contract** (`pkg/assets/locale.go`, `pkg/l10n/assets.go`):
  - `pkg/assets` defines `type LocaleCatalog interface { ResolvePath(name string) (string, bool); OnReload(fn func(groups []string, locale string)) (stop func()) }`, plus `WithLocaleCatalog(LocaleCatalog)` and `WithLocaleResolver(func(name string) (string, bool))`.
  - `*l10n.AssetCatalog` implements `ResolvePath(name string) (string, bool)` (resolving `name` for the current active locale with BCP-47 fallback to `BaseLocale`) so callers pass `*l10n.AssetCatalog` directly to `assets.WithLocaleCatalog(cat)` with no adapter.
  - `AssetCatalog.WatchLocale` also invokes registered `OnReload` listeners (inside `cx.Untrack`) when `len(affected) > 0`, so both `SetLocale` and `WatchLocale` trigger `assets.Manager` reloads consistently.
  - Logical URIs stay unmodified on stored `assetSpec` values; resolution runs at load/reload time, preserving an `"asset:"` scheme prefix when the resolved path has no URI scheme.
  - On `OnReload(groups, locale)`, `Manager` reloads **only** the listed groups that are currently loaded or loading (skipping idle groups so unvisited scenes are never eagerly loaded), preserves in-flight waiters across rapid locale switches, increments `Manager.Revision()` when a locale reload completes, and unsubscribes on scope disposal.
- **`game.yaml` `l10n.assetManifests` section** (`pkg/project/project.go`, `pkg/project/paths.go`, `website/public/schemas/game.v1.json`):
  - `File.L10n` (`*project.L10n`) holds `AssetManifests []string` (`yaml:"assetManifests,omitempty"`).
  - `Validate` refuses invalid relative paths, non-`.yaml`/`.yml` paths, and duplicate entries; `Clone` deep-copies the slice; `pathFields` emits `FieldL10nAssetManifest` so `PathRefs`, `EachPath`, `refs`, `game mv`, and `game index` track declared manifest files automatically.
- **Localized asset manifest scanning and rewriting** (`pkg/tooling/refs/scan.go`):
  - `refs` adds `KindAssetManifest` (`"asset_manifest"`) and `FieldAssetVariant` (`"asset variant"`).
  - Manifests are recognized both structurally (versioned YAML mappings with keys in `{version, base_locale, assets, groups}` and either `base_locale` or nested variant maps under `assets`) and explicitly via `project.FieldL10nAssetManifest` refs from `game.yaml`.
  - Every `assets.<name>.<locale>` path scalar is recorded as a root-relative `Ref`, so `game mv` rewrites paths in place losslessly (preserving comments and formatting) and `game index` tracks manifests and variant files in `game.index.yaml` without injecting `uid` fields into manifests.
- **Validation and non-fatal coverage warnings in `game check`** (`pkg/tooling/assetcheck/assetcheck.go`, `pkg/tooling/assetcheck/l10n_assets.go`, `internal/gamecli/check.go`, `pkg/editor/editorcmd/editorcmd.go`):
  - `assetcheck.Report` adds `AssetManifests int` and `Warnings []Problem`; `Report.OK()` continues to check `len(Report.Problems) == 0` so warnings never fail CI builds when base-locale fallback is intentional.
  - Declared manifests are parsed strictly with `l10n.ParseAssetManifest`; missing variant files are recorded as errors in `Report.Problems` with exact file/line (and moved-file hints); incomplete locales from `AssetCatalog.CheckMissing` audited against the project's string-table locales (or catalog locales when no string tables exist) are recorded in `Report.Warnings` and printed to `stderr` as `file:line: warning: ...`.
- **Visual novel template localized emblem** (`template/visualnovel/template/` mirrored to `internal/gamecli/_templates/projects/visualnovel/`):
  - Embeds `assets/assets.yaml` and per-locale PNG emblems (`assets/locales/{en,zh-Hans}/title_emblem.png`), loaded via `l10n.AssetCatalog` (`LoadAssetManifestYAML`, `OnReload`, `SetLocale`, `Read`) so switching language on the title screen reloads the `"title"` asset group and updates the rendered emblem while remaining compatible with the pinned `github.com/nsgo-dev/game` version in `go.mod.tmpl` under `GOWORK=off`.

## Alternatives considered

1. **Import `pkg/l10n` directly in `pkg/assets`**: rejected because `pkg/l10n` pulls `golang.org/x/text` CLDR formatting tables into every caller; a two-method `LocaleCatalog` interface keeps `pkg/assets` decoupled while letting `*l10n.AssetCatalog` satisfy it directly via `ResolvePath`.
2. **Report missing per-locale variants in `Report.Problems` instead of `Report.Warnings`**: rejected because missing variants fall back to `base_locale` at runtime and are an expected intermediate state during translation; adding `Report.Warnings` keeps `game check` exit status 0 while surfacing exact coverage percentages and missing asset names on `stderr`.
3. **Add `l10n.assetManifests` to `template/visualnovel/template/game.yaml` and call `assets.WithLocaleCatalog` inside the template**: rejected because generated project CI tests run `GOWORK=off` against the `github.com/nsgo-dev/game` version pinned in `go.mod.tmpl`, whose `pkg/project.Parse` (`KnownFields(true)`) and `pkg/assets` do not yet know those additions; using the existing `l10n.AssetCatalog` APIs in the template keeps `GOWORK=off` green until the template pin advances, while `pkg/assets/locale_test.go` exercises full `assets.Manager` + `WithLocaleCatalog` integration under `nsgotest`.

## Consequences

- **Benefits**: games gain zero-boilerplate locale-aware asset loading and selective group reloads; `game check` catches broken variant paths as errors and surfaces translation coverage gaps as warnings; `game mv` and `game index` keep localized asset manifests in sync automatically; `template/visualnovel` demonstrates live localized asset switching.
- **Costs and known limits**: `assetcheck.Report` gains `AssetManifests` and `Warnings` fields and `Summary()` now includes asset manifest and warning counts when non-zero; `template/visualnovel` can adopt `game.yaml`'s `l10n.assetManifests` and `assets.WithLocaleCatalog` once its `go.mod.tmpl` pin is bumped past this change.
