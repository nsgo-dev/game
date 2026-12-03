# Agent Note: CSG op on a root combiner and on a combiner's first child

Status: implemented

## Problem

`sceneformat` required `op` on every CSG combiner and documented it as "how this node combines with the nodes before it", but `scenemodel.Build` folds a combiner's CSG children left to right: the first CSG child becomes the result as is, and only each later child is applied with its own `op`. A combiner's own `op` is read only when that combiner is itself a later child of another combiner. So a root combiner's required `op` had no effect (`subtract` built the same mesh as `union`), and a first child's `op: subtract` built a plain solid, with no diagnostic from `sceneformat.Validate` or `game check` (#3088).

## Decision

The format follows what `Build` does; `Build` is unchanged.

- `CSGDoc.Op` is optional on a combiner as on a primitive, default `union`. `validateCSG` no longer rejects a combiner without one. The `CSGDoc` and `CSGDoc.Op` comments, the generated scene schemas, and `docs/en|zh/world3d.md` state that `op` applies only to a CSG child after the first in its combiner.
- `game check` (`sceneCheck.csgOp` in `pkg/tooling/assetcheck/scene.go`) reports, as a problem at the line of `csg.op`, an `op` other than `union` on a CSG node that is not inside a combiner and on the first CSG child of a combiner. Children without `csg` are skipped when finding the first CSG child, as `Build` skips them. `union` and an omitted `op` are accepted in both places, so existing scenes that wrote `op: union` on every root combiner, as the old rule required, stay clean.

## Alternatives considered

- Make `Build` honor the root combiner's `op`, for example "first child minus the rest" for a root `subtract`. That gives `op` two meanings depending on nesting (how the children fold at the root, how the node joins its siblings elsewhere), and the nested meaning would still need a rule for the first child. The fold-left rule with per-child `op` is what the docs' room example already relies on, so the format follows it.
- Reject the ignored cases in `sceneformat.Validate`. That would make scenes that load today fail to load at runtime over a field that never changed their output; `game check` is where authoring mistakes with file and line are reported, next to the existing "CSG shape must be a child of a CSG combiner" problem.

## Consequences

- A root combiner can be written as `csg: {collision: true}`; `op: union` stays valid.
- An author who writes `op: subtract` on a root combiner or on a first child learns from `game check` that it does nothing, instead of from the rendered mesh.
- Scenes that put a non-`union` `op` in either place now fail `game check`; they built the same mesh without that `op`, so removing it changes nothing.
- See [2026-11-29-csg-scene-format-1394.md](../architecture/2026-11-29-csg-scene-format-1394.md) for the CSG scene record.
