# Agent Note: 3D animation graph resource and runtime

Status: implemented

## Problem

3D animation state machines, blend spaces, one-shots, additive layers, time modifiers and bone masks existed only as Go-built values (`anim3d.StateMachine`, `anim3d.LayerStack`, `anim3d.BoneMask` with joint indices and Go closure conditions). Graphs could not be authored or diffed as plain-text YAML, validated with file and line diagnostics by `game check`, or driven with `OneShot`, `TimeScale`, `TimeSeek`, `AddNode`, `BlendNode` and `StateMachine.Travel`.

## Decision

Keep the schema in `pkg/resource` (`resource.AnimGraph`, `type: animgraph`, `version: 1`) and bind and evaluate it in `pkg/anim3d` (`anim3d.LoadGraph`, `anim3d.ParseGraph`, `anim3d.BuildGraph`) on top of the existing runtime types (`StateMachine`, `BlendSpace1D`, `BlendSpace2D`, `LayerStack`, `BoneMask`) plus new `PoseSampler` nodes (`OneShot`, `TimeScale`, `TimeSeek`, `AddNode`, `BlendNode`) and `StateMachine.Travel`.

### Format and validation boundary

- `pkg/resource/animgraph.go` validates structural YAML schema rules (strict `KnownFields(true)`, `version: 1`, unique parameter/layer/state names, exactly one pose source per layer and state, ordered 1D blend samples, finite non-negative durations and weights, and declared parameter types for blends, one-shots, time modifiers and weights). It cannot import `pkg/animclip` without a cycle because `pkg/animclip` imports `pkg/resource`.
- `pkg/anim3d/graph.go` resolves every clip by glTF animation name via `ClipFromGLTF`, resolves every mask bone name through `doc.Skins` (falling back to `doc.Nodes` only when `doc.Skins` is empty, so non-skin mesh nodes are refused on skinned rigs), and compiles every transition `when` expression with `animclip.CompileCondition` against the declared `float`/`bool`/`trigger` parameters.
- `resource.Library` caches the raw YAML bytes of each loaded or reloaded resource (`Library.Source(path)`) so `anim3d.LoadGraph(lib, path, doc)` locates cross-resource clip, bone and condition errors through `loaderr.Locate` with the exact file, line and column.
- `pkg/tooling/assetcheck/animgraph.go` checks every `*.animgraph.yaml` / `*.animgraph.yml` in a project against its referenced `model:` glTF file during `game check`.

### Runtime invariants

- YAML-authored `float32` second values (`xfade`, `fadeIn`, `fadeOut`, `time`) convert to `time.Duration` via their shortest decimal representation (`graphDurationFromSeconds`) so `0.1` becomes `100ms` rather than `100ms+1ns`, matching fixed-step `Update` increments.
- `LayerStack.Evaluate` unwraps `OneShot`, `AddNode`, `TimeScale` and `TimeSeek` samplers via `samplerLayerOverlay` so dynamic fade/additive weights and untargeted-joint preservation work identically whether nodes are composed in Go or loaded from YAML.
- `StateMachine.Travel` runs BFS over `sm.transitions` for the shortest path and pauses automatic conditional transitions until the travel completes or is cancelled by `SetState`, `Restart` or `CancelTravel`, preventing opposing conditions from hijacking intermediate hops.
- `Graph.SetFloat`, `Graph.SetBool` and `Graph.Trigger` accept both declared parameter names (`speed`, `attack`) and path syntax (`parameters/speed`, `parameters/<node>/blend_position`, `parameters/<layer>/weight`, `parameters/<layer>/fire`).

## Alternatives considered

- **Importing `pkg/animclip` from `pkg/resource` to compile `when` conditions inside `AnimGraph.Validate`**: rejected because `pkg/animclip` already imports `pkg/resource`, which would create a package cycle; validating conditions in `pkg/anim3d` and `pkg/tooling/assetcheck` keeps the dependency graph acyclic while still locating errors to the exact line.
- **Building a separate evaluator instead of instantiating `StateMachine` and `LayerStack`**: rejected because duplicating crossfade, foot-phase synchronization and event-weight logic risks drift between Go-built and YAML-loaded graphs; instantiating the existing types guarantees pose equivalence.
- **Allowing `Travel` to teleport directly to disconnected states**: rejected because `StateMachine.SetState` already provides direct jumps; restricting `Travel` to declared transition paths preserves graph invariants and returns `false` for unreachable targets.

## Consequences

- Authors, editors and agents can edit, diff and `game check` 3D animation graphs as deterministic YAML while getting identical poses to Go-built machines and layers.
- `resource.Library` retains one raw byte slice per loaded resource path in memory to power file-and-line diagnostics for cross-resource loaders (`LoadGraph`), a small linear memory cost per loaded YAML file.
- `AnimGraph.Validate` alone does not parse `when` expressions or check glTF clip/bone existence; callers validating a standalone graph against a model must use `anim3d.LoadGraph`, `anim3d.ParseGraph`, `anim3d.BuildGraph` or `assetcheck.Check`.
