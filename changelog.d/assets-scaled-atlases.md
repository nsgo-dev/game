### Added

- `game/pkg/project`, `game/pkg/tooling/atlaspack`, `game/pkg/tooling/assetbuild`, `game/pkg/tooling/assetcheck`: atlas targets in `game.yaml` accept `scales` (values in `(0, 1]`, mutually exclusive with `scale`, deduplicated and sorted descending) to pack deterministic reduced-scale variants (`name@<s>x.json`/`png`, or `name-N@<s>x` for multi-page atlases) with identical frame names and point-space coordinates; `game check` verifies variant `meta.scale`, frame-name parity and completeness (#1623).
- `game/pkg/assets`, `game/pkg/quality`: `assets.WithAtlasScale` and `Manager.SetAtlasScale` resolve `name@<s>x` atlas variants when present and fall back to the full atlas (taking effect on the next group load with no hot swap); `quality.Preset` gains `AtlasScale` (`atlas_scale`, default `0.5` / `1` / `1`) and `quality.Selector.AtlasScale` exposes it (#1623).

### Changed

- `game/pkg/project`: `AtlasTarget` adds `Scales []float64`, making `AtlasTarget` non-comparable (#1623).
