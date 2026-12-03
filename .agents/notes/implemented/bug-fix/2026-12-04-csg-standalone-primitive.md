# Agent Note: standalone CSG primitives are valid everywhere

Status: implemented

## Problem

A CSG primitive outside a combiner (an object with `csg: {shape: ...}` whose parent is not a CSG combiner) got three verdicts (#3087). `game check` reported `CSG shape "box" must be a child of a CSG combiner` (`csgObject` in `pkg/tooling/assetcheck/scene.go`), `sceneformat.Validate` accepted it, and `scenemodel.Build` rendered it on purpose: any CSG object not inside a combiner goes through `builder.csgObject` in `pkg/scenemodel/csg.go`, documented as evaluating "a root CSG object (combiner or standalone primitive)", and `collision: true` gives it a collider. A tool trusting `Validate` and the runtime shipped scenes `game check` rejected, and a project following `game check` had to wrap every blockout box in a one-child `union`.

## Decision

The runtime is authoritative: a standalone primitive is valid and is evaluated on its own as a root CSG object, with its `op` ignored (there is nothing before it to combine with). `assetcheck` drops the error and the combiner tracking it alone needed (`objectsInCSG` folded back into `objects`), keeping the `csg.mesh` and `csg.path` checks. The `CSGDoc` comment, the generated scene schemas and `docs/{en,zh}/world3d.md` state the rule. `TestCSGChecks` runs one scene at a layer root and one under a non-CSG parent through `game check`, `sceneformat.Parse` and `scenemodel.Build` and requires all three to accept it and Build to draw it.

## Alternatives considered

- Make standalone primitives invalid in `sceneformat.Validate` and have `scenemodel.Build` refuse them: it breaks scenes that already render, removes a supported runtime path (standalone primitives with colliders), and forces a one-child `union` around every single blockout shape for no runtime reason.
- Demote the `game check` error to a hint: the scene is correct, so any finding is noise that teaches authors to ignore check output.

## Consequences

`game check`, `sceneformat.Validate` and `scenemodel.Build` agree on standalone primitives. A primitive's `op` only matters inside a combiner; behavior of `op` on a combiner's first child and on root combiners is tracked separately (#3088).
