# Agent Note: Smart-object scene component, spatial index, BT actions, editor slots, and 3D registry

Status: implemented

## Problem

The initial smart-object registry in [AI smart-object slots](./2026-11-29-ai-smart-objects.md) scanned objects linearly, matched literal tag strings only, had no scene YAML authoring format or editor visualization, had no behavior-tree actions, and had no 3D variant (#1726). Designers could not place interaction slots on benches or workstations in `*.scene.yaml` or adjust slot offsets and facing angles in the editor, and templates had no working example.

## Decision

Complete smart-object support across `pkg/ai`, `pkg/ai/smart3d`, `pkg/sceneformat`, `pkg/tooling/assetcheck`, `pkg/editor`, and `template/rpg2d` while preserving 100% API compatibility on stable `pkg/ai`:

- **Spatial hash and concurrency in `pkg/ai`**: `SmartObjects` indexes enabled objects in an internal float64 uniform-grid spatial hash (`smartGrid`, avoiding experimental imports from stable `pkg/ai`) with exact `math.Hypot` radius filtering and automatic linear fallback when the queried cell span exceeds object count. It guards against non-finite coordinates/rotations/radii, supports object-level `Tags`, hierarchical tag matching via `internal/tagmatch`, nestable `SmartTagQuery` (`All`/`Any`/`None`), predicate `Filter`, `Unregister`, `SetPosition`, `SlotWorldPose`, timed leases (`ClaimWithTimeout`/`Step`), `ReleaseAll`, and `ClaimedBy`. A `sync.Mutex` guards internal state and is always released before invoking `onReleased` or `Filter`, preventing both data races and re-entrancy deadlocks. `SmartClaim` stays a comparable three-string struct for stable API compatibility.
- **Behavior-tree actions**: `pkg/ai/smart_bt.go` adds `FindSmartObjectAction`, `ClaimSlotAction`, and `UseSlotAction` (and `SmartObjectActions` / `RegisterSmartObjectActions` for `*.bt.yaml` bindings under `find_smart_object`, `claim_slot`, and `use_slot`). `UseSlotAction` checks `Use` every tick and releases the claim on completion or `Reset` (preemption).
- **3D registry (`pkg/ai/smart3d`)**: An experimental package mirroring `pkg/ai/cover3d` and `pkg/ai/perception3d` on `math3d.Vec3` and `math3d.Quat`, sharing `ai.SmartClaim`, using `spatial/index.Hash[string]` on XZ plus exact 3D sphere distance checks.
- **Scene component (`smart_object`, version 1)**: `pkg/sceneformat` adds `FieldSmartSlots` and `SmartSlotDoc` (`id`, `offset`, `offsetZ`, `facing`, `tags`, `behavior`, `params`) with strict unknown-field, duplicate-ID, and non-finite checks. Canonical encoding (`canonicalComponentMap`) writes slots in fixed key order with compact flow `[x, y]` offsets and sorted `params` keys so scenes round-trip identically whether parsed with or without a `ComponentRegistry`. `builtinComponentsSchema` includes `smart_object` so `tools/gameschema` publishes it in `scene.v*.json`, and `pkg/tooling/assetcheck` validates `smart_object` tags against `tags.yaml`.
- **Editor overlays and handles**: `pkg/editor/smart_object_editor.go` draws slot connectors, circular markers, facing arrows, and `id · behavior` pills in the 2D viewport, adds undoable `PlaceSmartObject`, `AddSmartSlot`, and `RemoveSmartSlot`, exposes draggable `Handle2DSmartSlot` and `Handle2DSmartSlotFacing` handles on the selected object, and adds an Inspector Add Slot button.
- **Template adoption**: `template/rpg2d` places `pond-bench` and `garden-bench` in `scenes/town.scene.yaml` (synced into `internal/gamecli/_templates/projects/rpg2d`), populates an `ai.SmartObjects` registry using APIs compatible with its pinned `go.mod.tmpl` under `GOWORK=off`, runs two ambient townsfolk via behavior trees so they never share a seat, and lets the player rest on a free bench seat.

## Alternatives considered

### Keeping `slots` as untyped `map[string]any` without `FieldSmartSlots`

Strongest argument: avoids adding a new `FieldKind` constant to `pkg/sceneformat`. Rejected: `ComponentRegistry.Resolve`, `SceneSchema` JSON Schema generation, and editor Inspector rendering all dispatch on `FieldKind`; without `FieldSmartSlots`, unknown slot fields and duplicate slot IDs would not be caught during `ParseWith` or validated by YAML language servers.

### Modeling smart-object slots as child `ObjectDoc` nodes instead of a `slots` list

Strongest argument: child objects already have transform gizmos in the editor. Rejected: a single bench would split into three scene-tree entries whose names could collide or be detached independently, complicating prefab overrides, atomic disable/destroy semantics, and YAML readability compared to one self-contained `smart_object` component.

### Importing `pkg/spatial` or `pkg/tags` directly from `pkg/ai`

Strongest argument: reuses `spatial/index.Hash` and `tags.QueryDoc` directly in 2D `SmartObjects`. Rejected: `pkg/ai` is Stable while `pkg/spatial`, `pkg/spatial/index`, and `pkg/tags` are Experimental (`repocheck` forbids Stable packages from importing Experimental packages). Using `internal/tagmatch` and a compact internal float64 grid keeps `pkg/ai` dependency-clean while experimental `pkg/ai/smart3d` reuses `pkg/spatial/index` and `pkg/tags` directly.

## Consequences

- Benefits: deterministic spatial-hash discovery in 2D and 3D, strict schema-validated YAML authoring with lossless round-trips, visual slot editing in the 2D editor with undo/redo, zero-leak BT actions, and a working town-bench example in `template/rpg2d`.
- Costs: `pkg/sceneformat.FieldKind` gains one component-specific kind (`FieldSmartSlots`), and `SmartObjects` acquires a mutex on each registry operation (uncontended overhead is small and eliminates race hazards in multi-goroutine simulations).
