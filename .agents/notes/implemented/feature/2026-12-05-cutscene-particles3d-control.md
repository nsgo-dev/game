# Agent Note: Cutscene control clips play 3D particle definitions

Status: implemented

## Problem

A timeline `control` clip could only name a 2D particle definition (`particles`), placed at the target's 2D `X`, `Y` plus `offsetX`, `offsetY`, even when the timeline poses a 3D scene. A version 1 `Emitter3DConfig` file was refused by the 2D parser, and `particles3d` was an unknown clip field, so a 3D cutscene had no way to time a particle effect (#3266).

## Decision

`Clip.Particles3D` (`particles3d`) is the third mutually exclusive content path of a control clip, next to `cutscene` and `particles`. A `particles3d` clip takes an optional `target` and `offset: [x, y, z]`; `offset` is in the target's local space (world space without a target). The format refuses `offset` on a 2D `particles` clip and `offsetX` / `offsetY` on a `particles3d` clip, each at its own field path, so the wrong pair never parses and is then silently ignored.

A `particles3d` clip makes the cutscene 3D: `Validate` refuses it next to a 2D-only action at `tracks[i].clips[j].particles3d` (or at the later action), and `NewTimelinePlayer` refuses it against a 2D scene or a scene older than version 4 at the same path.

At runtime the clip shares `particleControlRuntime` with 2D clips: the definition comes from `TimelineTarget.LoadParticles3D` or from `FS` through `particles.UnmarshalConfig3DYAML`, seed 0 becomes 1, and the player builds a CPU `particles.Emitter3D` whatever the definition's `simulation` says. `evalControlParticles` sets `Position` to the target's world transform applied to `offset` and `Rotation` to the target's world rotation composed with the definition's own rotation, then replays with the same fixed 60 Hz steps, remainder handling, 3600-step cap and reset on a backward seek as the 2D path. `TimelinePlayer.ActiveParticleEmitters3D` returns the active emitters, including those of active nested cutscenes, and `TimelineTarget.OnControlParticles3D` reports each one's activation; `OnControlParticles` keeps its 2D signature and never sees a 3D emitter.

`game check` resolves and parses `particles3d` paths, and `tooling/refs` records them as `cutscene particles3d` so `game mv` and `game index` follow them.

## Alternatives considered

- **Reuse `particles` and detect 2D or 3D from the file**: no new field, but the clip's meaning would depend on another file's contents, `offsetX` / `offsetY` versus `offset` could not be validated without reading it, and the 2D loader's strict unknown-field check would have to be loosened.
- **Simulate through `particles.NewSimulatedEmitter3D` and the GPU path**: honors `simulation: gpu`, but the GPU simulator does not promise bit-for-bit replay, and `Seek` must give the same particles whatever order it is called in.
- **Accept the field now and leave the runtime for later**: a smaller change, but a valid clip that plays nothing is worse than a refused one, and the two hooks it would add would have no caller.

## Consequences

- **Benefits**: 3D cutscenes can time particle effects on a target with deterministic scrubbing, which golden renders and video export need; tooling follows the new path like the 2D one.
- **Costs**: `scenemodel.Renderer` does not draw the emitters yet; a game or headless renderer uploads `ActiveParticleEmitters3D` to its own `particles.GPUParticles3D`. The renderer draw hook and its goldens remain open on #3266. Effect files that mix 2D and 3D emitters are still unreachable from a control clip.
- **Testing**: `pkg/cutscene/format_test.go` covers the byte-identical round trip and every accepted and refused field combination with its path; `pkg/cutscene/timeline_particles3d_test.go` covers placement under a rotated parent, lifecycle callbacks, seed and loader use, nested cutscenes, `Seek` determinism after scrubbing, and the 2D-scene, old-version, missing-target and malformed-definition refusals; `pkg/tooling/assetcheck` and `pkg/tooling/refs` cover the new path.
