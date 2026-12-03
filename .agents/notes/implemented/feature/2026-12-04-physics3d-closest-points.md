# Agent Note: physics3d closest-points query

Status: implemented

## Problem

`pkg/physics3d` answered whether two shapes overlap (`TestShapes`) and when a moving shape would hit another (`ShapeCastShape`), but not how far apart two separated shapes are. The convex narrow phase already computed that distance in `gjk` and dropped it in `testConvex`, so callers that needed clearance, proximity or "is this piece floating" checks fell back to bounding-box gaps or reimplemented GJK (#3094).

## Decision

`ClosestPoints(a, b Shape) (pa, pb Vec3, dist float32, overlap bool)` in `shape.go` measures every leaf pair through `toCvx` and GJK (`closestConvex` in `gjk.go`), including spheres, capsules and boxes that `TestShapes` tests analytically, so all convex kinds share one exact, deterministic path. Core witness points are moved out by each shape's margin (sphere or capsule radius) along the line between the cores.

Overlap is decided by `TestShapes`, not by GJK, whenever the GJK gap is at or below the pair's tolerance (`convexTol`). This keeps `overlap` identical to `TestShapes(a, b).Hit` (the analytic box and sphere tests count exact touching as no hit, GJK would count it as touching within tolerance). Overlapping pairs return distance 0 and `TestShapes`' contact `Point` as both points; touching pairs return distance 0, `overlap` false and the touching points. Pairs clearly apart never call `TestShapes`.

Compounds are measured child by child with `CompoundChild.LocalShape`, like `testCompoundShapes`: the first overlapping child ends the search, otherwise the nearest child wins and the first wins a tie. Trigger children are measured too, as `TestShapes` tests them. A shape the narrow phase cannot use (degenerate cylinder, hull without geometry, empty compound) is infinitely far: `+Inf`, zero points.

## Alternatives considered

### Returning a negative signed distance (EPA depth) for overlapping shapes

Strongest argument: one call gives a continuous signed distance across contact. Rejected for now: `TestShapes` already returns the depth and normal, and the box and sphere pairs would need a second EPA path whose depth could disagree with `TestShapes`' analytic depth. Callers that need depth call `TestShapes` when `overlap` is true.

### Triangle mesh, heightfield and world queries

Strongest argument: the issue lists them as optional and they would let a tool measure against level geometry. Not done here: they need a BVH search with a growing query box and a max-distance and layer API on `World`, which is a separate design; `ClosestPoints` covers every `Shape` kind.

## Consequences

Separated-shape distances are exact to about `1e-6` of the shapes' size for every `Shape` pair. `ClosestPoints` costs one GJK run for separated pairs and an extra `TestShapes` call only for pairs within tolerance of touching. Mesh and heightfield distance remain unmeasured.
