# Agent Note: Scene object groups, indexed ECS group queries, and tree navigation

Status: implemented

## Problem

Scene objects had IDs, names, components, and properties, but no groups or tags in the YAML scene format, and `BuiltScene.Object(id)` only resolved full prefixed IDs such as `enemy_1/body`. 3D nodes had `scene3d.Node.AddTag`/`FindByTag` and `FindByName`, while scene files could not populate them and 2D built scenes and `entities.World` had neither group queries nor `Hierarchy2D` sibling reordering, subtree traversal, and ancestor checks (issue #1357, part of #1354).

## Decision

### Scene format `groups` field and override semantics

- `ObjectDoc.Groups []string` (`yaml:"groups,omitempty"`) is optional across all scene format versions (`MinVersion`..`CurrentVersion`), so the scene `version` stays unchanged and existing files remain valid.
- `ObjectOverride.Groups *[]string` (`yaml:"groups,omitempty"`, helper `sceneformat.Strings(...)`) replaces the target object's group list rather than merging lists, distinguishing an omitted field (`nil`, preserving inherited/instanced groups) from an explicit empty slice (`groups: []`, clearing inherited/instanced groups).
- `sceneformat.ValidGroupName` enforces component-name identifier rules (non-empty, starts with `[A-Za-z_]`, continues with `[A-Za-z0-9_-]`), reporting malformed names via `*sceneformat.FieldError` (wrapped in `*loaderr.Error` with exact YAML file, 1-based line, field path, and fix hint, surfaced directly by `game check` / `pkg/tooling/assetcheck`).
- `Encode` passes through `canonicalGroups` (alongside `canonicalComponents` and `canonicalTilemaps`) to sort and deduplicate groups deterministically without mutating the caller's `*SceneDoc`, preserving explicit `groups: []` on overrides for lossless round-trips.
- Instanced (`ObjectDoc.Scene`) and inherited (`SceneDoc.Inherits`) objects keep their groups unless overridden; 3-way `Merge` compares canonicalized groups and emits a `ConflictField` on `groups` only when both sides change groups differently.
- `SpawnEntities` / `SpawnEntitiesWith` (plus runtime `BuiltScene.Instantiate` and `InstancePool.Spawn`) attach `entities.Groups` when `len(o.Groups) > 0`; `BuildNodes3D` calls `n.AddTag` for each canonical group name so 2D ECS and 3D scene trees share one authored field.

### Zero-allocation `entities.World` group index and `Hierarchy2D` navigation

- `World` assigns every live entity a monotonically increasing `spawnSeq uint64` (updated on `Spawn`, `applySpawn`, and `Restore`) and maintains `groupIndex map[string]*groupBucket` where each bucket keeps `entities []Entity` and parallel `seqs []uint64` sorted by `spawnSeq`.
- Appending a newly spawned entity is O(1); out-of-order additions and removals binary-search `seqs` in O(log N). While `iterDepth > 0` during `World.InGroup`, removals write a `Zero` tombstone into `entities[pos]` without zeroing `seqs[pos]` (keeping binary search valid and active loop indices unshifted), and additions that cannot append to `entities` land in append-only `pendingAdd` (merged in spawn order when `iterDepth` returns to `0`, and merge-walked via a sorted snapshot view by nested `InGroup` calls without shifting `pendingAdd`). `World.clearEpoch` guards loops against `Clear`/`Reset`/`Restore`/`Dispose` inside callbacks.
- `Store[T]` carries a single `isGroups bool` flag set in `ensureStore` for `Store[Groups]` (using a pointer type assertion `any(s).(*Store[Groups])` with zero boxing allocations and zero `init()` hooks), so `Set[Groups]`, `Remove[Groups]`, `Commands` (`SetLater`/`RemoveLater`), `World.Destroy`, `Clear`, `Reset`, and `Restore` keep `groupIndex` in sync automatically alongside `World.AddToGroup` and `World.RemoveFromGroup`.
- `Hierarchy2D` adds `Index(e)`, `MoveChild(child, index)`, `IsAncestor(a, e)` (bounded by `len(h.nodes)`), and `EachDescendant(e, fn)` using a dedicated stack-framed `descStack []Entity` separate from `h.stack` so callbacks that call `SetPosition` or `Sync` cannot clobber the active traversal stack.

### `BuiltScene.InGroup` and `BuiltObject.Find`

- `BuiltScene` maintains `groups map[string][]*BuiltObject` populated in deterministic build order during `Build`, updated in document order on `Instantiate` and `InstancePool.Spawn`, and compacted on `teardownSubtree`. When no member of `group` is pending deferred free, `InGroup` returns a capacity-capped slice of the bucket directly with zero heap allocations; when a member of `group` is pending deferred free, it returns a freshly filtered slice of live objects so nested `InGroup` loops never alias or overwrite each other's backing array.
- `BuiltObject.Find(path)` walks slash-separated relative segments with `strings.IndexByte` (zero allocations), supporting `.` and `..`, skipping dead/pending-free children, and matching each child segment in priority order: exact `ID`, local ID suffix after the last `/` (so `"body/sprite"` works identically on plain, instanced `"enemy_1/body"`, and nested-instanced `"wave_1/enemy_1/body"` trees), then display `Doc.Name` (`"Body/Sprite"`).

### Editor Inspector `GROUPS` section

- `pkg/editor` exposes undoable `SetObjectGroups`, `AddObjectGroup`, and `RemoveObjectGroup` (including override support on instanced/inherited objects and `RevertObjectOverrideField(id, "groups")`), renders a Spec-tokenized `GROUPS` section in `InspectorView` with removable chips and inline validation feedback, and includes `obj.Groups` in the inspector structural rebuild key.

## Alternatives considered

- **Scanning `Store[Groups]` linearly in `World.InGroup`**: avoids maintaining `groupIndex`, but scales with all grouped entities instead of the queried group and cannot guarantee spawn order across recycled slots without sorting on every query.
- **Merging `ObjectOverride.Groups` additively instead of replacing**: additive overrides cannot remove an inherited group without adding a separate `removeGroups` field. Using `*[]string` replacement keeps the YAML schema minimal while cleanly distinguishing omitted (`nil`) from cleared (`groups: []`).
- **Reusing `Hierarchy2D.stack` inside `EachDescendant`**: would save one slice header on `Hierarchy2D`, but `Sync` and `markDirtyRoot` reset `h.stack[:0]`, which would silently corrupt an active `EachDescendant` traversal if a callback moved an entity or synced transforms.

## Consequences

- **Benefits**: 2D `BuiltScene`, 2D ECS `World`, and 3D `scene3d.Node` all share one authored `groups` field; `World.InGroup`, `FirstInGroup`, `BuiltScene.InGroup`, `BuiltObject.Find`, and `Hierarchy2D` navigation all run with 0 heap allocations in steady state; zero `init()` hooks keep `examples/caverun` binary size unaffected.
- **Costs**: `World` stores one `uint64` per entity slot (`spawnSeqs`) and a per-group slice index when groups are used; `Hierarchy2D` carries one extra `descStack` slice (nil until `EachDescendant` is called).

Related: [entities deferred commands and lifecycle hooks](2026-12-01-entities-commands-hooks-1359.md), [runtime scene instancing](2026-12-02-scene-runtime-instancing.md).
