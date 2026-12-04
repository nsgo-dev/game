# Agent Note: Add the 3D aim cutscene track

Status: implemented

## Problem

3D timeline actors and cameras could follow moving targets, but other scene objects had to use hand-keyed rotations. This made turrets, heads and spotlights drift when a target moved.

## Decision

Add a built-in `aim` track. Each clip names exactly one target object or world point and turns the driven object's local -Z axis toward it. `axis: yaw` applies only the horizontal heading correction. The player restores the authored rotation before each evaluation, computes the target pose in world space, maps it into the object's parent space and blends the result with the preceding pose. Validation rejects missing targets, self/descendant targets, invalid axes and 2D scenes.

## Alternatives considered

- Requiring a registered custom track would leave `game check` and headless tools unable to validate the format.
- Baking rotations into actor clips would not follow a target whose path changes.

## Verification

`go tool nsgo test ./pkg/cutscene -run 'TestTimelineAim' -count=1` passes. `go tool nsgo check ./pkg/cutscene` passes.

## Consequences

Aim tracks add a deterministic declarative orientation primitive for scene objects. They run before camera evaluation and before IK, so later tracks can build on the aimed pose. Normal-map projection and full decal rendering remain separate features.
