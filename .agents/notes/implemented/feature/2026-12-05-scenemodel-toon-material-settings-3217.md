# Agent Note: scenemodel keeps a material file's toon settings before drawing them

Status: implemented

## Problem

A material file accepts `shading: pbr | unlit | toon` and a `toon` block (`bands`, `rim`) since [material file maps](../../implemented/architecture/2026-11-29-material-file-maps-1384.md), but `scenemodel.MaterialFromFile` dropped both, so a `shading: toon` surface drew as smooth PBR and nothing in a built scene recorded that the author asked for cel shading (#3217). `resource.Material` only checks that `toon.bands` is non-negative, while [render3d's toon shading](2026-11-24-render3d-toon-shading.md) needs a whole number from `render3d.MinToonBands` to `render3d.MaxToonBands` (2..8).

## Decision

This is the first step of #3217: the material model and its validation, without the drawing path.

- `scenemodel.Material` gains `Shading MaterialShading` (`MaterialPBR` as the zero value, `MaterialUnlit`, `MaterialToon`) and `Toon ToonShading{Bands int; Rim float32}`. `MaterialFromFile` sets `Shading` from `shading`, and under `shading: toon` copies the toon block, a zero `bands` becoming `render3d.DefaultToonBands`. `Toon` stays zero for any other shading, so a PBR material's `Material` compares equal to what it was before. glTF materials are always `MaterialPBR`.
- `MaterialFromFile` does not validate. `Build`'s private `materialFromFile` rejects a toon `bands` that is not zero and not a whole number in 2..8, returning a private `materialFieldError` with the material-file path `["toon", "bands"]`.
- `locateBuildError` and `locateCSGError` append a `materialFieldError`'s path to the object's `material` field path, so `errors.As` finds a `*sceneformat.FieldError` such as `[layers 0 objects 1 material toon bands]`. The tail names a field in the material file, not the scene; a tool that cannot find it in the scene points at `material`, as `FieldError` documents for fields the document leaves out.
- `MaterialID` stays keyed by file path, so two files that differ only in `shading` already get different IDs.
- `Renderer` reads neither field yet. `DrawPipeline`, the lit fragment and the per-draw uniform are unchanged, so every PBR golden stays byte-identical, and `toon` and `unlit` surfaces still draw lit. The docs and doc comments say so explicitly; the toon pipeline variants, the banded-diffuse fragment body, goldens and the `render3d.EvaluateToon` parity test remain open on #3217.

## Alternatives considered

- Rejecting fractional or out-of-range `toon.bands` in `resource.Material.Validate`: the error would carry the material file's own line through `loaderr`, which is the better long-term home, but it changes what `resource.Parse` accepts for every consumer of material files, and #3217 asks for a build-time `FieldError` in the scene path, matching [build field paths](../bug-fix/2026-12-04-scenemodel-build-field-paths.md).
- Returning a bare `*sceneformat.FieldError{Path: ["toon", "bands"]}` from `materialFromFile`: `errors.As` on `Build`'s error finds the outer `FieldError` first, whose path ends at `material`, so the inner path would only be reachable by walking the chain past it.
- Drawing toon in the same change: it needs toon variants of every sided/blend pipeline (plus mirrored and lightmap variants), a fragment body on both the storage-buffer and fallback preludes, uniform layout changes and new goldens, which is a separate reviewable unit.

## Consequences

A built scene now records which shading each material file asks for, and a bad `toon.bands` fails `Build` with a path a tool can follow instead of being silently truncated. The cost is that `shading: toon` still renders as PBR until the drawing step lands, so the field is documented as kept but not drawn. `pkg/scenemodel/material_toon_test.go` covers the shading mapping, default and explicit bands, distinct `MaterialID`s, and the `FieldError` path for bands 1, 9 and 2.5 on a primitive and on a CSG shape.
