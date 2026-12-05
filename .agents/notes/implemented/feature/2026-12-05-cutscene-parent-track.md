# Agent Note: Cutscene parent track attaches a 3D scene object to another for a clip's span

Status: implemented

## Problem

A 3D timeline cutscene could not make one object follow another (#3246). A scene object's parent is fixed by where it sits under `children:` in the scene file, and none of the track kinds touches parenting, so the only way to show a hand picking up a cup and carrying it was a `move3d` on the cup that re-traces the hand's motion by hand. That copy drifts as soon as the hand's motion, an animation clip or an `ik` track on the arm changes. A game-registered custom track could do it in Go, but files that use one fail `Parse` in every tool that does not register the same kind.

## Decision

`parent` is a built-in track kind (`cutscene.TrackParent`). The track's `target` is the object being carried; each clip names the object it follows in `parent` (required), with `keepWorld` (a `*bool`, omitted means `true`, kept omitted on a round trip), and with `keepWorld: false` optional `pos` and `euler` (degrees, the scene's `rotX`/`rotY`/`rotZ` convention). `hold` is accepted; `easeIn`, `easeOut` and `easing` are refused, since an attachment is all or nothing. `parent` and `keepWorld` are refused on clips of every other kind (`hasParentClipFields`), and the parent check refuses the copy, ik and aim fields. The kind is 3D only: `cutsceneHasDimensions` counts it as 3D and `Parse` refuses it next to 2D actions.

Evaluation lives in `pkg/cutscene/timeline_parent.go`:

- During a clip the target's world matrix is the parent's current world matrix times the clip's offset. With `keepWorld: false` the offset is `TRS(pos, euler, 1)`. Otherwise it is `parentWorld(s)⁻¹ · targetWorld(s)` at the clip's start `s`, so the target's world pose is continuous at the start.
- After a clip with `hold` the target stays at its release matrix, `parentWorld(e) · offset` at the clip's end `e`, until the track's next clip. After a clip without `hold` the track leaves the target to the other tracks. The clip that applies at time `t` is the latest one starting at or before `t`; clips are sorted and never overlap, so this is exact.
- Offsets and release matrices come from the scene as the timeline poses it at `s` and `e`, never from playback history, so `Seek(t)` equals stepping to `t`. Before each 3D `applyPose`, `prepareParentPass` computes every offset and release matrix the frame needs: `evalParentProbe` restores the base snapshots and replays actors (without callbacks), animations and the parent tracks before the one being computed (and the earlier clips of the same track) at `s` or `e`, then reads the world matrices. Each request names an earlier track, or an earlier clip of the same track, so the recursion ends, and results are memoized for the frame in `parentPass`. The real pass then restores everything and evaluates normally, so a probe leaves nothing behind. The probe runs before the pass because it rewrites the scene, which would clobber a pass in progress.
- `placeWorld3D` writes the target's local transform in the space of its authored parent, `parentWorld⁻¹ · world`, decomposed into position, rotation and scale, to its `scene3d.Node` and its scene object, as `writeActor3D` writes both. The scene graph is never changed, so `Encode`, `Reset` and the scene `scenemodel` builds keep the authored hierarchy. A matrix that needs shear is not written and leaves the target to the other tracks that frame.
- `restorePose3D` (shared by `applyPose` and the probe) resets every parent track's target to its construction pose at the start of each pass, alongside the ik, aim and animation restores.
- Parent tracks are evaluated after actor, animation and activation tracks and before `aim`, `ik` and camera tracks, in file order, so a parent moved by `move3d`, an animation or an earlier parent track in the same frame is followed, and aim, ik and camera clips see the carried object where it is.

`NewTimelinePlayer` (when it has a scene) refuses a `target` or `parent` the scene does not have, a `parent` that is the target or below it, and a parent whose world matrix does not decompose under the target's authored parent, each at its field path (`tracks[i].target`, `tracks[i].clips[j].parent`). `game check` refuses the same objects and a pre-v4 or 2D scene, and `tooling/refs` lists `parent` in `Project.CutsceneObjects`.

## Alternatives considered

- Reparenting the node with `scene3d.Node.SetParent(parent, keepWorld)` at clip entry and `Detach` at exit: it reuses the scene graph's own solve, but the document tree would no longer match the node tree, `Encode` and `Reset` would have to undo it, and the result would depend on the order frames were played, so `Seek` and stepping would disagree.
- Capturing the `keepWorld` offset when playback first reaches the clip: one matrix product instead of a probe pass, but `Seek` into the middle of a clip would see a different pose than stepping, and seeking backwards would keep a stale offset.
- Blending attachments with `easeIn`/`easeOut` weights: smoother pickups, but the release pose of a held clip with an ease-out is ill-defined and a half-weighted attachment has no physical meaning for carrying; refusing the fields keeps the format honest and can be relaxed later.
- Caching offsets for the player's lifetime instead of per frame: cheaper, but an offset would go stale when the game moves an object the timeline does not drive.

## Consequences

Pick up, carry, hand over and drop are expressed as a relationship in shared cutscene files that every tool parses and renders headless. The cost is one extra transform pass per active `keepWorld` clip per frame (two for a held clip), and a parent track's target is reset to its construction pose at the start of each frame for the whole cutscene, so a transform the game sets on it during playback does not survive. A parent track does not see objects placed by later parent tracks or by aim and ik tracks. `pkg/cutscene/timeline_parent_test.go` covers carrying, continuity at the clip start, release with and without `hold`, a rotating non-uniformly scaled parent, `keepWorld: false` with `pos`/`euler`, two clips on one track and a chain of tracks, `Seek` against stepped `Update` and back and forth, `Reset`, the scene-document path and the `NewTimelinePlayer` refusals; `parent_contract_test.go` covers the byte-for-byte round trip and the `Parse` refusals; `pkg/tooling/assetcheck` and `pkg/tooling/refs` cover `game check` and the object listing. This extends [the ik track note](2026-12-04-cutscene-ik-track.md).
