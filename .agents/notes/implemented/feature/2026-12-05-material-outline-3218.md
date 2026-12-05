# Agent Note: Material files carry an optional outline block

Status: implemented

## Problem

`render3d` has a complete inverted-hull outline (`ToonOutlineWGSL`, `ToonMaterial.OutlineColor`/`OutlineWidth`/`OutlineClipSpace`, `SmoothOutlineNormals`), but it is reachable only from Go through `ToonRenderer`. A material file had no way to ask for an outline: `outline` was refused as an unknown field, so scene files authored as text could not express silhouette lines at all (#3218). This change is the format step of #3218; the `scenemodel` build mapping and outline draw pass follow separately.

## Decision

`resource.Material` gains `Outline *OutlineSettings` (`yaml:"outline,omitempty"`), a top-level block independent of `shading` and `toon`, so PBR and unlit surfaces can be outlined as well as toon ones:

```yaml
outline:
  color: '#101018'
  width: 2
  space: screen
```

- `color` is required and must be a valid CSS color; alpha 0 disables the outline without removing the block.
- `width` is required and must be finite and greater than 0. A zero width is refused rather than read as "off", because the color's alpha already expresses "off" and a silent zero would hide a typo.
- `space` is `screen` (width in pixels at the render's height, matching `OutlineClipSpace`) or `world` (width in world units); empty means `screen`, and the empty value is not written back, so the round trip is byte-for-byte.
- `outline` is refused together with `shader`, like every other built-in surface field, because a shader material passes its values through `params`.
- Unknown keys inside `outline` are refused by the strict decoder, like every other material block.

The field is a pointer so "no outline" stays absent from the file and from `Encode`. Because it is a pointer, every place that copies a material field by field has to know about it: `resource.Clone` (`cloneMaterial`) deep-copies it, and `sceneformat`'s local-material hot reload compares it in `materialsEqual`, copies it in `cloneMaterialCopy`, and merges it as one unit with `mergeLocalPtr`: a local copy that has edited any outline field keeps its whole outline across a reload, and an untouched local copy picks up the file's new outline.

The JSON schema is generated from the Go types by `tools/gameschema` and stays version 1, because the addition is optional and changes no existing field's meaning.

## Alternatives considered

- Nesting the outline under `toon` (`toon: {bands, rim, outline: {...}}`), as #1384's proposal sketched: it matches `ToonMaterial`, which owns the outline in `render3d`, but it would tie silhouettes to toon shading, while #3218 wants outlines on PBR and unlit surfaces too.
- A value struct (`Outline OutlineSettings`) with the zero value meaning "no outline", as `toon` does: no nil checks and no clone or merge wiring, but `width` and `color` could then never be required, since an unset block and a half-written one look the same.
- Merging the outline per field on hot reload, as `toon.bands` and `toon.rim` are: it would keep a local color edit while taking a new width from the file, but pointer fields in local-material sync (`opacity`, `roughness`, `alpha.cutoff`) are merged as a unit, and splitting one would need nil-aware handling of an outline added or removed on either side.

## Consequences

Material files with `outline` parse, validate with `loaderr` paths (`outline.color`, `outline.width`, `outline.space`) and round-trip unchanged, but nothing draws them yet: `scenemodel.MaterialFromFile` ignores the block until the #3218 render pass lands, and `docs/*/resources.md` says so. `pkg/resource/material_outline_test.go` covers parsing, the round trip and each refused value, `pkg/resource/clone_test.go` checks the clone does not share the outline, and `pkg/sceneformat/material_test.go` checks hot reload of an outline-only change into local copies.
