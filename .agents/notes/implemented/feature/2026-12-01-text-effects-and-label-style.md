# Agent Note: Text effects rendering, screen/theme fields, and labelStyle resource

Status: implemented

## Problem

After the shared `text.TextEffects` contract landed in [text-effects-contract](../../implemented/feature/2026-11-29-text-effects-contract.md), only `SDFFont` rendered an outline; bitmap fonts, platform text, rich text markup, and `gameui` widgets ignored `TextEffects`, screen and theme YAML files could not author text effects, there was no reusable `labelStyle` resource for sharing a look across labels, and `CheckScreen` / `game check` flagged readable outlined white text on bright backgrounds as low contrast.

## Decision

1. **Shared points-based `TextEffects` rendering across all four text paths**:
   - `TextEffects.Outline`, `Shadow`, and `ShadowBlur` are expressed in **points** so one `TextEffects` value works consistently across bitmap, SDF, platform, rich text, `gameui`, themes, screens, and `labelStyle`.
   - `SDFFont` preserves `SDFOptions.Outline` in ems for backward compatibility, converts `SDFOptions.Effects.Outline` from points to ems using the active em size when `SDFOptions.Outline` is unset, and renders drop shadows as a cached silhouette pass plus metric-derived underline/strikethrough rectangles.
   - Bitmap `Font.Draw` caches dilated per-glyph outline and shadow silhouettes (keyed by rune, page, frame, radius, color, and atlas image version/pointer) and reuses layout, sprite, batch, and unit-rectangle path scratch storage so unchanged text draws with `0 B/op, 0 allocs/op`.
   - Platform `DrawPlatform` uses `core.Drawing.SetShadow` and `StrokeText` (with `LineWidth = 2*Outline` and round joins) before `FillText`, clearing shadow between stroke and fill to avoid double-shadowing, and derives underline/strike rectangles from `d.TextMetrics`.
   - `ParseRich` parses `[outline=N color=...]`, `[shadow=dx,dy color=... blur=...]`, `[u]`, and `[s]` into `RichStyle.Effects`, strictly refusing malformed or unclosed tags back to verbatim plain text.
2. **`gameui` integration, YAML formats, and outline-aware contrast checking**:
   - `Theme.TextEffects`, widget `Effects` fields (`Label`, `Button`, `Toggle`, `Slider`, `ProgressBar`, `List`, `TouchButton`, `TextField`, `TextArea`), and `TextDrawParams.Effects` carry resolved effects; `drawText` preserves the existing `FillText` fast path when effects are zero and delegates to `text.DrawPlatform` otherwise.
   - `ScreenNodeDoc` (`screen.v1.json`) gains `outline`, `outlineColor`, `shadow`, `shadowColor`, `shadowBlur`, `underline`, and `strike` on text-bearing node types only (`label`, `button`, `touch_button`, `prompt`, `action_bar`, `text_field`).
   - `resource.Theme` gains optional `outline`, `outlineColor`, `shadow`, `shadowColor`, `shadowBlur`, `underline`, and `strike`, applied onto `gameui.Theme.TextEffects`.
   - `resource.LabelStyle` (`type: labelStyle`, `version: 1`) holds font, size, weight, italic, color, and effects, integrates with `resource.Library` sharing and in-place `Reload`, and provides `Effects()`, `ApplyLabel`, and `PlatformStyle`.
   - `CheckScreen` (used by `game check`) measures WCAG 2.1 contrast against the effective outline color (composited over the fill/backdrop if translucent) whenever an outline is set on the node or inherited from `Theme.TextEffects`.
3. **Deterministic software golden rendering**:
   - `gametest.RenderOps` supports `core.DrawShadow` (with deterministic Gaussian blur) and line-width-expanded `core.DrawStrokeText` so golden tests for platform text and HUD overlays verify outlines and shadows headlessly.

## Alternatives considered

- **Keep `TextEffects.Outline` in ems across all backends**: rejected because pixel-art bitmap fonts, platform text, rich markup (`[outline=2 color=#000]`), and screen/theme YAML naturally author outline thickness in points/pixels rather than fractional ems. Converting points to ems inside `SDFFont` keeps `SDFOptions.Outline` (ems) backward-compatible while making `TextEffects` uniform everywhere.
- **Stamp bitmap outlines dynamically on every frame without per-glyph caching**: rejected because 8+ tinted draws per glyph per frame hurt batching and create double-dark alpha seams when semi-transparent outline colors overlap; caching a single premultiplied silhouette per `(glyph, radius, color)` eliminates overlap seams and enables zero-allocation steady-state drawing.
- **Add `labelStyle` inside `screen.v1.json` instead of `pkg/resource`**: rejected because `pkg/resource` already owns shared YAML resources with `Library` caching, hot reload, UID tracking, and `formattest` conformance; a `type: labelStyle` resource works across screens, code-built widgets, and `text.PlatformStyle`.

## Consequences

- **Benefits**: Every text path (`Font`, `SDFFont`, `DrawPlatform`, `RichText`, and `gameui`) shares one `TextEffects` value; bitmap outlines stay zero-allocation on unchanged text; HUDs over bright scenes stay legible and pass `game check` contrast checks when outlined; labels can share a hot-reloadable `labelStyle` YAML resource.
- **Costs**: `Font` retains up to 1024 cached outline/shadow glyph images plus small reusable scratch slices in `drawCache` (not safe for concurrent `Draw` calls on one `*Font`, matching `SDFFont`); `screen.v1.json` adds 7 optional fields on text-bearing nodes.

## Verification

- Golden-image tests in `pkg/text` (`bitmap_effects`, `sdf_effects`, `platform_effects`, `rich_effects`) and `pkg/gameui` (`hud_bright_before`, `hud_bright_after`, mirrored under `docs/screenshots/text-effects/`).
- `TestBitmapOutlineGlyphCacheAndZeroAllocs` and `BenchmarkBitmapFontDrawOutline` confirm `0 B/op, 0 allocs/op` on unchanged outlined bitmap text.
- `TestRichTextEffectsTagsParseAndRefuseMalformed` verifies valid tags and 24 malformed/unclosed cases.
- `TestFormatConformance` (`pkg/resource` and `pkg/gameui`), `go run ./tools/gameschema -check`, and `TestCheckScreenContrastUsesOutlineColor` (`pkg/gameui` and `pkg/tooling/assetcheck`) validate all format and contrast contracts.
