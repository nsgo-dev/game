# Agent Note: Deterministic texture seam and map tools

Status: implemented

## Problem

The renderer consumes normal maps and roughness-related texture data, but the repository had no deterministic way to check tile seams or derive maps from an ordinary image (issue #1942).

## Decision

`pkg/tooling/texseam` provides a ratio-based wrap check with a `1.3` default threshold (`Check`, `CheckWithThreshold`), edge repair that feathers opposite edges toward their average (`Fix`), a center-cross merge that keeps an edited tile only inside a feathered band (`Merge`), luminance height with a box blur (`Height`), central-difference normals (`Normal`), and inverted contrast-stretched roughness (`Roughness`). Every function is pure Go over `image.Image` and gives byte-identical output for the same input.

- **Sampling past the edges is explicit**: `Height` and `Normal` take a `SampleMode`. `Wrap` samples the opposite edge, so a seamless tile's blurred height and normal map stay seamless; `Clamp` repeats the edge pixel for sprites. A clamp-only blur would put a seam back into the derived maps of a tile that passed `Check`.
- **The green channel is explicit**: `Normal` takes a `GreenAxis`, because the two consumers in this repository disagree. `render3d`'s `NormalTexture` is glTF (+Y up, -V; `pkg/render3d/material.go`), while `lights2d.ShadeNormalMap` dots the decoded normal with a light vector in screen space where y grows downward (`pkg/lights2d/normalmap.go`). `GreenUp` serves the first and `GreenDown` the second; both encode a flat area as `(128, 128, 255)`.

## `game tex` exposes the package

`game tex` runs the same operations so the asset pipeline and an artist get identical files without a script: `-seamless-check` prints both ratios and exits non-zero on failure; `-seamless-fix`, `-normal` and `-roughness` write the repaired and derived PNGs; `-pot` rescales up to the next power of two; and `-material` writes a `.material.yaml` draft. `-sprite` selects `Clamp` and `GreenDown` for sprites, while the default `Wrap` and `GreenUp` serves tiles and `render3d` materials. A run writes one PNG named `<name>_<last stage>.png` beside the input, or to `-out`, and uses the documented defaults height blur 1, normal strength 1 and roughness contrast 1.

- **Power-of-two rescaling is wrap-aware**: `texseam.Scale` resamples each axis separately with a triangle filter and samples past the edges with the requested mode. `texseam.PowerOfTwoSize` rounds each axis up to the smallest power of two at or above it.
- **The material draft is a resource file, not ad-hoc YAML**: `-material` encodes a `resource.Material` (`type: material`, `version: 1`) with `texture`, `normalMap.texture`, `roughnessMap` and `repeat: true`. Paths are relative to the project root found through `game.yaml` above the input, and fall back to base names beside the material when no project is found. The draft names the PNG the run wrote for the texture when one stage transformed it, and the conventional `<name>_normal.png` and `<name>_roughness.png` for maps the run did not write, so `-normal` and `-roughness` stay independent outputs.
- **Generated Assets checks texture tiles**: `evaluateImageCandidate` adds a `Tiles seamlessly` check for the `textures` generator kind, reporting the left/right and top/bottom edge ratios against the `1.3` limit.

## Alternatives considered

- **Leaving seam repair and map authoring to external image tools**: no code to maintain, but output varies by tool and platform and does not run in headless builds.
- **Asking the generator for normal and roughness maps**: one less local step, but it adds a nondeterministic model call per map, so maps are derived locally from the same height image.
- **One fixed green convention**: a simpler signature, but either `render3d` materials or `lights2d` sprites would light from the wrong vertical side; flipping the channel by hand afterwards is easy to forget.
- **Rolling the tile 50% and cross-fading the center cross, as the issue describes**: keeps edge detail intact, but this slice repairs edges in place, which keeps the tile's framing; `game tex -seamless-fix` now exposes `Fix`, and a rolling repair can still be added beside it.
- **Rescaling with `x/image/draw`'s Catmull–Rom kernel**: simpler and already used for editor thumbnails, but its clamped edge weights give the two wrap edges different neighborhoods and put back the seam `Check` and `Fix` removed; a following `Fix` would blur the border again. The package filter is wrap-aware and takes `Clamp` for sprites instead.
- **Rounding a power-of-two conversion down or to the nearest**: down discards detail and can halve an axis where the nearest power is below it (1536→1024); the flag and `PowerOfTwoSize` round up, so 1536→2048 keeps detail.
- **Making `-material` derive and write both maps itself**: self-contained, but it would run two extra derivations and write two files on a flag the issue defines as writing a draft, and a person who wants one map already has `-normal` or `-roughness`; the draft names the conventional files instead.

## Consequences

- **Benefits**: texture processing is reproducible and usable without an AI service, by an artist's hand-painted tile as much as by a generator, and a material draft wires the result to the renderer without hand-editing YAML.
- **Costs and gaps**: `Fix` averages the two edge pixels, so the wrap seam becomes two equal columns and rows rather than a reconstructed transition. `AssetGenTextures` is still not generatable until #1748 adds its in-memory validator, so the `Tiles seamlessly` check runs on texture-kind candidates but no generator can produce them yet, and Pick does not derive maps from generator output; `game tex -normal -roughness` covers that path for people today.
