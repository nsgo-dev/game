### Added

- `pkg/tooling/texseam` gains `texseam.Scale` for wrap-aware or clamped triangle-filter resampling and `texseam.PowerOfTwoSize`, so a rescaled tile keeps its seam (#1942).
- `game tex` scales a texture up to the next power of two per axis (`-pot`), writes a deterministic `.material.yaml` draft naming the texture and its normal and roughness maps (`-material`), and derives sprite maps with clamped sampling and the green-down channel (`-sprite`) (#1942).
- Generated Assets adds a **Tiles seamlessly** style check for texture candidates that reports the left/right and top/bottom edge ratios against the interior and the pass limit (#1942).
