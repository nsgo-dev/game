# Agent Note: Material files carry rim, backlight and anisotropy settings

Status: implemented

## Problem

[PBR material features](../architecture/2026-11-29-pbr-material-features-1385.md) added `render3d.MaterialFeatures` (`RimFeature`, `BacklightFeature`, `AnisotropyFeature`) as runtime value types, but `resource.Material` had no matching fields, and `resource.Parse` refuses unknown fields, so an author could not write rim light, thin-surface backlight or anisotropic highlights in a `*.material.yaml` at all. #3224 asks for these three effects end to end, from material file to pixels; this change is its file-format slice.

## Decision

`resource.Material` gains three optional nested blocks, written after `toon` in struct order, so `Encode` output is deterministic and a file without them encodes byte for byte as before:

- `rim` (`RimSettings`): `amount` and `tint`, each from 0 to 1, the ranges `render3d.RimFeature` validates. `tint` 0 is a white rim and 1 a rim tinted by the base color.
- `backlight` (`BacklightSettings`): `color`, a CSS color parsed by `core.ParseColor`, and `strength`, a `*float32` of 0 or more that scales the color. `strength` is a pointer so that an explicit `strength: 0` (backlight off while keeping its color) differs from an absent strength, which means 1.
- `anisotropy` (`AnisotropySettings`): `strength` from -1 to 1, as `render3d.AnisotropyFeature.Strength`, and `rotation`, any finite number of radians that turns the tangent in the surface plane, as `KHR_materials_anisotropy`'s `anisotropyRotation`. A flow-map texture is out of scope.

`Material.Validate` refuses out-of-range and non-finite values with `loaderr` field paths (`rim.amount`, `rim.tint`, `backlight.color`, `backlight.strength`, `anisotropy.strength`, `anisotropy.rotation`), and refuses any of the three blocks together with `shader`, with the block name as the field, as it refuses the other built-in surface fields. The schema stays version 1 because every field is optional and changes no existing meaning; `website/public/schemas/resource.v1.json` is regenerated from the Go types.

Every copy of a material treats the new pointer as owned: `resource.Clone` and `sceneformat`'s `cloneMaterialCopy` copy `Backlight.Strength`, and local-material hot reload (`syncLocalMaterial`) compares and merges each new subfield like `toon`, so a reload that changes only these fields reaches objects with `localMaterial: true` while their own edits survive.

Nothing draws the fields yet: `scenemodel.MaterialFromFile` does not read them, and the shader variants, the CPU reference and the goldens that #3224 also asks for remain open there.

## Alternatives considered

- Reusing `render3d.RimFeature`, `BacklightFeature` and `AnisotropyFeature` directly in `resource.Material`: one set of types, but `resource` would import `render3d`, and the runtime types carry linear colors and flow-map handles that are not file data.
- Flat fields such as `rimAmount` and `backlightColor`: simpler validation, but it breaks the grouping that `alpha`, `depth`, `uv` and `toon` already use and that Godot and glTF authors expect.
- A non-pointer `backlight.strength` where 0 means 1: avoids a pointer, but makes `strength: 0` silently mean full strength.

## Consequences

Authors and agents can write the three effects in material files today, and the files will not change when renderers start drawing them. Until then a material that sets them renders exactly as one that does not, which `docs/en/resources.md` and `docs/zh/resources.md` say. `pkg/resource/material_features_test.go` checks the round trip of the issue's examples, the shader conflict and every range and non-finite refusal; `pkg/resource/clone_test.go` checks clone isolation of `Backlight.Strength`; `pkg/sceneformat/material_test.go` checks that a reload of only these fields is merged.
