# Agent Note: Multi-segment 2D Bézier paths and path2d / path_follow2d scene components

Status: implemented

## Problem

`pkg/tween` previously exposed only single-segment `QuadraticBezierCurve` and `CubicBezierCurve`, `CatmullRomCurve`, and `PolylineCurve`. Authors could not define multi-segment cubic Bézier curves with per-anchor relative `in`/`out` handles, could not query the closest point or arc-length offset on a path, could not tessellate a curve into evenly spaced points, could not offset a `PathFollower` laterally or longitudinally relative to the tangent, and could not store 2D paths or path followers in `.scene.yaml` files.

## Decision

1. **`pkg/tween` multi-segment `BezierPath` (`pkg/tween/bezier_path.go`)**:
   - `BezierPoint{Pos, In, Out}` stores relative `In`/`Out` handles (matching vector tools and Godot's `Curve2D`).
   - `BezierPath` is immutable after construction (`NewBezierPath` / `NewBezierPathWithInterval`, default `DefaultBezierBakeInterval = 5`) and implements `Curve` via a flat per-segment cumulative arc-length lookup table integrated with 5-point Gauss-Legendre quadrature and safeguarded Newton-bisection inversion. Keeping `points` and `closed` unexported prevents post-construction mutation from desynchronizing the baked table and satisfies `Curve.Closed() bool`.
   - Total LUT samples (`131072`), control points (`65536`), and `EvenPoints` output (`65536`) are strictly capped; non-finite coordinates, speeds, offsets, distances, and step sizes are sanitized to prevent `NaN`/`Inf` propagation or OOM.
   - `ClosestDistance` and `ClosestPoint` use per-segment control-polygon AABB culling, 24-interval coarse local-minimum bracketing, safeguarded Newton-Raphson refinement, and golden-section fallback for cusps and corners, breaking ties deterministically toward the smaller arc-length offset with zero heap allocations.
   - `FollowerOptions` adds `HOffset` (across the tangent, along the Y-down right-hand normal `(-ty, tx)`) and `VOffset` (along the tangent `(tx, ty)`), and `PathFollower` adds `SeekDistance(dist)`.

2. **`pkg/sceneformat` `path2d` and `path_follow2d` components (`pkg/sceneformat/path2d.go`)**:
   - Adds `FieldBezierPoints` (`[]PathPoint2D`) to `FieldKind` (outside `IsShape()` so existing 2D polygon shape editors do not misinterpret Bézier handles as plain vertices) with strict key checking (`x, y, inX, inY, outX, outY`), finite checks, and a `MaxPath2DPoints = 4096` cap.
   - Registers versioned (`Path2DComponentVersion = 1`) built-in components `path2d` (`version`, `closed`, `bakeInterval`, `points`) and `path_follow2d` (`version`, `speed`, `loop`, `pingPong`, `rotates`, `hOffset`, `vOffset`, `startProgress`, `rotationOffset`, event `completed`) in `SceneSchema(nil)`, `tools/gameschema`, and `pkg/editor`'s `builtinEditorComponents`.
   - `canonicalComponentMap` wraps `path2d.points` and `[]PathPoint2D` in `flowPathPoint2DList` so every YAML encode emits compact deterministic flow items `- {x: ..., y: ..., inX: ..., inY: ..., outX: ..., outY: ...}` in fixed key order with `-0` normalized to `0`.
   - `sceneformat.Build` populates `BuiltScene.Paths2D` (local-space `*tween.BezierPath` per `path2d` object) and `BuiltScene.PathFollowers` for children with `path_follow2d` whose parent carries `path2d`, positioning each child at `startProgress` immediately on `Build`. `BuiltScene.Update` (via `UpdateWithViews`) advances followers before `Notifiers`, emitters, and skeletons, updating `Object.Doc`, calling `Object.Sync()`, and calling `Physics.syncMovedObject2D` when physics is attached.

## Alternatives considered

- **Exporting `Points` and `Closed` fields directly on `BezierPath`**: Go forbids a struct from having both a field and a method named `Closed`, which conflicts with `Curve.Closed() bool`, and mutable exported `Points` would let callers invalidate the baked LUT silently. Exposing defensive `Points()` and `Closed()` methods keeps `BezierPath` immutable and `Curve`-compatible.
- **Reusing `FieldPointList` (`[][2]float64`) with flat 6-tuples or separate handle arrays for `path2d.points`**: Flattened arrays are error-prone to hand-edit and diff in YAML review and diverge from the object-per-point `{x, y, inX, inY, outX, outY}` schema. Adding `FieldBezierPoints` with `PathPoint2D` enforces unknown-key refusal and generates a precise JSON Schema.
- **Transforming `path2d` into world space inside `BuiltScene` and writing world coordinates onto children**: Writing world coordinates onto a child of a transformed `path2d` parent would double-apply the parent's transform during `BuiltObject.Sync()`. Keeping `BuiltScene.Paths2D` in each path object's local space lets `BuiltObject.Sync()` compose arbitrary parent transforms, rotation, and scale cleanly.

## Consequences

- **Benefits**: Designers and agents can author smooth 2D cubic Bézier routes and moving platforms/patrols directly in `.scene.yaml` with strict schema validation, deterministic YAML round-trips, zero-alloc runtime queries, and automatic `BuiltScene.Update` stepping (including synced 2D physics colliders and `on_screen` notifiers).
- **Costs**: `pkg/sceneformat` now imports `pkg/tween` (adding no new transitive third-party packages because `pkg/tween` depends only on `pkg/tilemap`, `nsgo/core`, and the Go standard library), and `FieldKind` gains one additional variant (`FieldBezierPoints`) that inspector widgets handle explicitly.
- **Verification**: Covered by `-race` tests in `pkg/tween/bezier_path_test.go` (arc length, closed/open closest queries, cusps, even spacing, offsets, determinism, zero allocations) and `pkg/sceneformat/path2d_test.go` (YAML round-trip, unknown-field refusal, caps, local/world extraction, `BuiltScene.Update` stepping, signals, and determinism), plus `tools/gameschema -check` and `internal/repocheck`.
