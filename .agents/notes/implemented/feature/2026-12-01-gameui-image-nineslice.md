# Agent Note: Nine-Slice Sidecars, Tiled NineSlice, and the Image Screen Node

Status: implemented

## Problem

Nine-slice drawing existed separately in `pkg/sprite` (`sprite.NineSlice`, with `TileCenter`) and `pkg/gameui` (`gameui.NineSlice`, without `TileCenter`), but neither could be driven from authored plain-text assets. `sprite.LoadAtlas` already populated `Atlas.Slices` from Aseprite `meta.slices`, leaving plain PNGs with no way to declare nine-slice insets in `*.import.yaml` or emit them from the atlas packer. In `*.screen.yaml` (see [Declarative YAML Screen Files](./2026-11-25-gameui-screen-files-yaml.md) and [Image-Filled Progress Widget](./2026-11-28-gameui-image-progress.md)), `sprite_row` was the only sprite-backed node and `ScreenBuildOptions.Sprites` carried no inset metadata, forcing skinned panels and tiled backgrounds back into Go code (#1340).

## Decision

### Import sidecar and atlas packing (`pkg/importsettings`, `pkg/tooling/atlaspack`, `pkg/tooling/assetbuild`)

- `importsettings.Image` gains an optional `NineSlice *NineSlice` (`yaml:"nineSlice,omitempty"`) with non-negative integer pixel fields `left`, `top`, `right`, and `bottom`. `Parse` refuses unknown fields, negative values, all-zero `nineSlice: {}`, and insets that overlap across `image.slice` cell dimensions (`left + right >= width` or `top + bottom >= height`), returning `*loaderr.Error` values with line and fix.
- `NineSlice.ValidateBounds(bounds)` enforces the same overlap invariant against decoded PNG bounds. `assetbuild` locates any bounds failure against the raw sidecar bytes via `loaderr.Locate` so the error names the sidecar file, line, column, and fix.
- `atlaspack.Input` and `atlaspack.Frame` gain `NineSlice *NineSlice`. Inputs with `NineSlice` bypass transparent-border trimming (`cfg.Trim && nineSlice == nil`) so packed frame dimensions match the authored source insets, and `encodeAtlasJSON` emits deterministic `meta.slices` entries (keyed by frame name, sorted by frame name) with `bounds: {0, 0, w, h}` and `center: {left, top, w-left-right, h-top-bottom}`. `sprite.LoadAtlas` reads these unchanged into `Atlas.Slices`, producing identical `sprite.Insets` to an equivalent Aseprite export at any `meta.scale`.
- Texture-only targets refuse `image.nineSlice` just as they refuse `slice`, `pivot`, `collision`, and `points`.

### Game UI widgets, screen format, and static checks (`pkg/gameui`, `pkg/tooling/assetcheck`)

- `gameui.NineSlice` gains `TileCenter bool`, tiling the center region at its natural size with cropped trailing edge tiles to match `sprite.NineSlice`.
- `*.screen.yaml` (version unchanged at 1; additive change) gains node type `image` (`NodeImage`) with `sprite`, `spriteFrame`, `scale` (`simple` default | `nine_slice` | `tile`), and fallback `background`. `ValidateScreen` restricts `scale` to `image` nodes, restricts `spriteCount` to `sprite_row` only, and refuses `scale: nine_slice` without `sprite`.
- `ScreenBuildOptions` gains `SpriteInsets func(path, frame string) (NineSliceInsets, bool)`. `NineSliceInsets` shares the exact field layout (`Left, Top, Right, Bottom float32`) of `sprite.Insets` so callers can convert values from `Atlas.Slices` directly without coupling `pkg/gameui` to `pkg/sprite`.
- `BuildScreen` constructs `*gameui.Image` widgets that render `simple`, `nine_slice`, and `tile` modes and participate in `SetHidden` and `deviceClasses` visibility.
- `assetcheck` records `Atlas.Slices` keys per atlas and reports `image` nodes with `scale: nine_slice` whose atlas frame has no entry in `meta.slices`, whose atlas reference omits `spriteFrame`, or whose plain PNG lacks a valid `image.nineSlice` sidecar (also checking sidecar bounds against the PNG size), reporting file, line, and node ID.
- Both `website/public/schemas/import.v1.json` and `website/public/schemas/screen.v1.json` are regenerated from Go struct definitions via `tools/gameschema`.

## Alternatives considered

- **Storing nine-slice insets directly on each `*.screen.yaml` node**: would let a screen override insets per instance without editing sidecars, but every panel, button, and bar sharing the same art would duplicate pixel margins across screens and drift whenever art is redrawn. Authoring insets once on the image resource (in `*.import.yaml` or Aseprite `meta.slices`) matches asset ownership and keeps screens declarative.
- **Trimming nine-slice inputs in `atlaspack` and rebasing insets**: would save transparent margin pixels on panels with drop shadows, but trimming strips outer transparent borders irreversibly, breaking intentional corner glow/shadow padding and diverging from Aseprite's untrimmed slice coordinates. Skipping trim only for inputs that set `NineSlice` preserves exact insets with zero impact on non-nine-slice sprites.
- **Allowing `left + right == width` (zero-width center) in `NineSlice.ValidateBounds`**: Aseprite's JSON parser tolerates `center.w == 0`, so allowing equality would match raw JSON decoding. Rejected because both `sprite.NineSlice.Draw` and `gameui.NineSlice.Draw` skip zero-width spans, leaving a transparent gap whenever the panel stretches wider than its source size; requiring `left + right < width` and `top + bottom < height` guarantees a positive stretchable center.
- **Importing `pkg/sprite` into `pkg/gameui` for `sprite.Insets`**: would avoid defining `gameui.NineSliceInsets`, but `pkg/gameui` intentionally stays independent of `pkg/sprite` and already defines its own `gameui.NineSlice`. Matching `sprite.Insets`'s struct layout gives callers a zero-boilerplate Go type conversion `gameui.NineSliceInsets(ins)`.

## Consequences

- **Benefits**: UI panels and tiled fills move out of Go code into plain-text `*.import.yaml` and `*.screen.yaml` files; packed PNGs and Aseprite exports share one `meta.slices` / `Atlas.Slices` runtime path; `game check` catches missing nine-slice insets before runtime; schema versions remain `1` with zero breaking changes.
- **Costs**: Nine-slice PNGs packed into atlases are not trimmed, so authors should avoid excessive empty canvas padding around nine-slice art. `ScreenBuildOptions` callers using `scale: nine_slice` must wire `SpriteInsets` alongside `Sprites`.
- **Verification**: Covered by unit and round-trip tests in `pkg/importsettings`, `pkg/tooling/atlaspack`, `pkg/tooling/assetbuild`, `pkg/gameui`, `pkg/tooling/assetcheck`, and `tools/gameschema`, plus macOS before/after screenshots (`docs/screenshots/nine-slice/before.png` and `after.png`).
