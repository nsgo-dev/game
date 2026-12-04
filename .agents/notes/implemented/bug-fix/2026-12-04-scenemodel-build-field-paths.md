# Agent Note: scenemodel build errors identify object fields

Status: implemented

## Problem

`scenemodel.Build` reported model and material failures as plain wrapped strings even though CSG evaluation failures already returned `*sceneformat.FieldError`. Editors and headless tools had to parse wording such as `has no mesh` to decide whether `modelMesh`, `modelNode`, `model`, or `material` was the field to underline. CSG children also inherit a material from an ancestor, so walking the subtree from an error message could select the wrong declaration. The plain wrapping still preserved causes, but it did not provide a stable document path.

## Decision

Build marks errors at the boundary that knows the authored field. Primitive material overrides carry `material`, model loading and downstream model construction default to `model`, and missing explicit `modelMesh` or `modelNode` targets carry their exact fields. `BuildWith` and `BuildObject` translate these markers into `sceneformat.FieldError` paths after locating the object in the scene document. CSG material resolution carries the declaration path through inherited children and keeps the existing CSG field paths for geometry errors. All wrappers preserve the original error with `Unwrap`.

## Alternatives considered

- Parse the existing error strings at the caller: wording is a presentation detail and cannot reliably distinguish `modelMesh` from `modelNode` or an inherited material declaration.
- Return a new public error type from `scenemodel`: callers already consume `sceneformat.FieldError` for CSG and scene tooling, so another type would require duplicate path handling.
- Attach a field path to every lower-level glTF error: most lower-level errors do not know which scene object selected the model, and this would couple asset loaders to scene document paths.

## Consequences

Build diagnostics now have stable paths ending in `model`, `modelNode`, `modelMesh`, or `material`, including CSG material inheritance. `errors.Is` and `errors.As` continue to traverse the original causes. Internal marker types remain private and are removed when errors leave the builder.

The tests cover all four object fields, inherited CSG materials, parent immutability, and the existing full scenemodel package suite. The English and Chinese scenemodel guides describe the `FieldError` contract.
