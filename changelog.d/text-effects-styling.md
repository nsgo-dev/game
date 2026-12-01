### Added

- `game/text`: render outlines, drop shadows, underline, and strikethrough via `TextEffects` across bitmap (`Font.Draw` with per-glyph silhouette caching and zero per-frame allocation for unchanged text), SDF (`SDFFont.Draw` and `DrawWorld`), platform (`DrawPlatform` via `StrokeText` and `SetShadow`), and rich text (`[outline=N color=...]`, `[shadow=dx,dy color=...]`, `[u]`, `[s]` tags) (#1418).
- `game/gameui`: add `Effects` to text-bearing widgets, `Theme.TextEffects`, `TextDrawParams.Effects`, screen YAML fields (`outline`, `outlineColor`, `shadow`, `shadowColor`, `shadowBlur`, `underline`, `strike`), and outline-aware contrast checking in `CheckScreen` and `game check` (#1418).
- `game/resource`: add default text-effect fields to `Theme` and add the `type: labelStyle` (`resource.LabelStyle`) shared resource for reusable font, size, color, and text effects (#1418).
