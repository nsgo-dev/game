# Agent Note: Scaled sprite atlas variants and quality-driven loading

Status: implemented

## Problem

One release package previously shipped one resolution of every sprite atlas to every device. `game.yaml` only allowed a single integer `scale` per atlas target, `pkg/assets` had no way to pick a reduced-resolution variant at load time, and `quality.Preset` only scaled canvas resolution, particles, effects and shadows. On low-memory Android devices that start on the `Low` quality preset, decoding full-resolution 2048x2048 RGBA atlas pages (16 MiB each) still consumed four times the texture memory needed for half-scale art.

## Decision

Atlas targets in `game.yaml` accept an optional `scales` list (mutually exclusive with `scale`), with each value in `(0, 1]`, deduplicated and sorted descending on parse and encode (`project.AtlasTarget.Scales`, reflected in `website/public/schemas/game.v1.json`). For each reduced scale `s < 1`, `atlaspack.Options.ScaleFactor` downscales input images with a premultiplied-alpha box filter, scales collision shapes, named image points and nine-slice insets by `s`, writes `meta.scale` as `s`, and appends `@<s>x` before the file extension. `assetbuild` builds all declared scales under the single atlas target, cleans up removed scale variants via both cache tracking and `extraPages`, and `assetcheck` (`game check`) verifies that every reduced-scale variant carries a matching `meta.scale`, holds identical frame names to its base atlas (union across multi-page exports), and that no declared scale is missing once any variant of a target is built.

At run time, `quality.Preset` gains `AtlasScale` (`atlas_scale`, default `0.5` / `1` / `1` for `Low` / `Medium` / `High`, omitting `atlas_scale` in YAML defaults to `1` for backwards compatibility), and `quality.Selector.AtlasScale` exposes the active preset's scale as a `func() float32` alongside [adaptive canvas resolution](2026-11-30-quality-canvas-resolution.md). `assets.WithAtlasScale(func() float32)` and `assets.Manager.SetAtlasScale(float32)` make `Group.AddAtlas`, `Manager.LoadAtlas`, and `Group.AddScene` resolve `name@<s>x.json` and `name@<s>x.png` when `s` lies in `(0, 1)` and fall back to the full atlas on missing-file errors (`fs.ErrNotExist`, `core.ErrAssetNotFound`, or HTTP 404). `pkg/assets` does not import `pkg/quality`, keeping the runtime dependency graph and binary size budgets minimal. Scale changes take effect on the next group load after `Release`; already-loaded groups are not hot-swapped.

## Format and naming contract

- **Page naming**: Single-page variants write `<name>@<s>x.json` and `<name>@<s>x.png`; multi-page variants place `@<s>x` before the extension (`<name>-<page>@<s>x.json` / `<name>-<page>@<s>x.png`) rather than `<name>@<s>x-<page>.png`. NSGo's `core.ImageSource.Density()` parses the trailing `@<number>x` suffix before `.png`, so placing `@<s>x` at the end of the stem ensures `Density()` returns `s` for both single-page and multi-page atlases, and lets `pkg/assets` resolve variants uniformly by inserting `@<s>x` before the file extension.
- **Point-space equivalence**: Because `sprite.LoadAtlas` divides packed frame rectangles, offsets, source sizes, shapes, points and nine-slice insets by `meta.scale`, reduced-scale variants load in the same game points as full-scale atlases while reporting reduced `PageWidth` and `PageHeight` to [decoded asset memory tracking](2026-11-28-assets-memory-budgets.md).
- **Load order for reduced scales**: When a reduced scale is active, `pkg/assets` reads the variant JSON first and only prefetches or fetches the chosen scale's image, avoiding decoding a full-size 1x page when the reduced variant is present.

## Alternatives considered

- **Name multi-page reduced variants `<name>@<s>x-<page>.png`**: Matches naive prefix substitution on `Options.Name`, but breaks NSGo's `ImageSource.Density()` parser (which requires the stem to end in `x`) and forces loaders to parse page numbers before inserting `@<s>x`.
- **Hot-swap loaded atlases when quality changes**: Would immediately free memory after an adaptive downgrade, but triggers mid-frame I/O, asynchronous texture reloads and frame hitches during gameplay. Deferring scale changes to the next group load matches scene-scoped loading and avoids gameplay hitches.
- **Have `pkg/assets` import `pkg/quality` directly**: Would allow `assets.WithQuality(sel)` without a callback, but couples `pkg/assets` to `pkg/quality` and pulls extra code into games that do not use `pkg/quality`. A `func() float32` callback accepts `sel.AtlasScale` directly with zero coupling.

## Consequences

- **Benefits**: One build can ship 1x and 0.5x atlas pages together, cutting decoded RGBA atlas memory by 75% on Low-preset devices with identical frame names and point coordinates. `game check` catches mismatched or missing variants in CI, and projects without reduced variants fall back transparently to full atlases.
- **Costs**: Shipping both `1` and `0.5` variants increases on-disk/packaged asset size by roughly 25% for atlases that opt into `scales: [1, 0.5]`. Adding the slice field `Scales []float64` makes the experimental `project.AtlasTarget` struct non-comparable.
