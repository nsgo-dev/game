# Agent Note: Runtime scene instancing, prefix rules, in-place Signals mutation, and zero-alloc pooling

Status: implemented

## Problem

Previously, `sceneformat` could only instance one scene file inside another ahead of play through static `ObjectDoc.Scene` expansion in `Resolve` before `Build`. A running `BuiltScene` had no way to add a saved scene file at run time (or remove it cleanly across `BuiltScene.Doc`, draw batches, 2D/3D physics, 2D lighting, 2D navigation, ECS entities, and signal connections), and `Signals` was a fixed snapshot that forced callers to rebuild with `Connect` (dropping queued events and `once`-connection state) whenever objects came or went (issue #1355, part of #1354, building on #1282 and #1359).

## Decision

### Runtime ID prefix rule and root container

`BuiltScene.Instantiate(doc, resolver, opts)` wraps every instanced scene under a root `ObjectDoc` / `BuiltObject` placed at `(opts.X, opts.Y)` on `opts.Layer` (optionally parented under `opts.Parent`), with all top-level objects of `doc` across its layers attached as `Root.Children` and every descendant ID and connection endpoint prefixed as `<prefix>/<id>`, matching static `ObjectDoc.Scene` expansion in `Resolve`.

- When `opts.Prefix` is non-empty, `Instantiate` uses it verbatim and refuses any collision with `BuiltScene.Objects` or `opts.Signals` (for either `<prefix>` or any `<prefix>/<childID>`).
- When `opts.Prefix` is empty, `Instantiate` derives `<base>` from `opts.Source` (file basename stripped of `.scene.yaml`, `.prefab.yaml`, `.yaml`, or `.yml`), falling back to `doc.Name`, then `"instance"`, and picks `<base>#<n>` using a monotonic per-base counter on `BuiltScene` (`prefixCounters`) that skips any already-occupied ID. Monotonic numbering ensures `BuiltScene.Instantiate` never silently aliases a previously freed ID or `*BuiltObject` pointer (`oldRoot.Freed()` remains `true`).
- Validation, static resolution (`resolveWithSource`, seeding `opts.Source` onto the cycle stack), runtime cycle/depth checks (`instantiateDepth`, `instantiateDocs`, `instantiateStack`, capped at `MaxSceneNesting`), tilemap rejection, asset loading, transform decomposition, physics/lights/nav/notifier/behavior decoding, `ComponentType.Spawn` planning, and `Signals` pre-binding all run before mutating `BuiltScene` or `BuiltScene.Doc`, so any error leaves every subsystem unchanged.

### `Signals` in-place mutation contract and `*ObjectDoc` rebinding

`Signals` is no longer snapshot-only (extending [scene-signals-listen-and-timer](./2026-11-28-scene-signals-listen-and-timer.md)):

- `Connect` retains its `*ComponentRegistry`, enabling `Signals.Add`, `Signals.AddEntities`, and `Signals.Remove` to mutate the connection, listener, timer, and entity tables in place without disturbing queued events or `once`-connection `done` flags on other objects.
- `Signals` maintains incoming-binding (`inBindings`), per-object listener (`listenersByObj`), and active wildcard (`wildcards`) indices so `Add` subscribes active wildcard listeners to newly spawned objects, `Remove` unwires both outgoing and incoming bindings and drops queued events raised by removed objects in O(deg + queue), and `memberRef.joined` precomputes `"component.event"` to avoid string allocations on hot paths.
- Because `LayerDoc.Objects` and `ObjectDoc.Children` are value slices (`[]ObjectDoc`), appending on `Instantiate` or removing on `Free` can reallocate or shift sibling `ObjectDoc` addresses. `BuiltScene` rebinds affected `BuiltObject.Doc` pointers and notifies every tracked `*Signals` via `rebindDoc` so `Call.Source` and `Call.Target` always point to live `ObjectDoc` values inside `BuiltScene.Doc`.

### Deferred teardown and complete subsystem cleanup

`BuiltScene.Free(id string) bool` keeps the existing `bool` signature introduced by motion behaviors (preserving backward compatibility and idempotent double-free returning `false`) while extending teardown to every runtime subsystem: `BuiltScene.Doc` (objects and connections), `BuiltLayer` Z-order drawables and empty-batch pruning, `materialed`, `Notifiers`, `behaviors`, `animators`, `Physics` (2D and 3D), `Lights2D` (incremental light/occluder ownership tracking), `NavBake2D`/`NavMesh2D` (re-synced only when a freed object carried `navregion2d` or `nav_link`), all tracked `Signals`, and bottom-up `entities.World.Destroy`.

When called while `BuiltScene.UpdateWithViews`, `BuiltScene.StepWithViews`, or `PhysicsScene.Step` is active (`stepping > 0`), `Free` marks the subtree `pendingFree` immediately (so remaining loop iterations skip it and duplicate frees return `false`) and defers structural teardown to `flushPendingFrees` at the end of the step. `QueueFree` and `FlushFree` expose the same deferral outside those loops.

### Zero-allocation steady-state spawning via `InstancePool`

To satisfy 0-allocation steady-state spawning at 1000+ instances/sec without introducing ABA pointer aliasing on general `BuiltScene.Instantiate`, `BuiltScene.NewInstancePool` compiles a scene document once into reusable slots (`Prewarm`, `Spawn(x, y)`, `Free(inst)`). Slots pre-allocate their prefixed IDs, `ObjectDoc` child buffers, `BuiltObject`s, `sprite.Sprite`s, 2D `physics.Body`/`RigidBody`/`Trigger` bindings, `lights2d.Light`s, `Signals` `binding`s, and `Entities` maps; `BuiltLayer.batchPool`, `BuiltScene.lights2DSpare`, and `Signals.bindingSlicePool` recycle emptied containers so `Spawn` + `BuiltScene.Free` allocates zero heap objects per step after warm-up.

## Alternatives considered

- **Recycling auto-prefix slots and `*BuiltObject` pointers inside `BuiltScene.Instantiate` itself**: would avoid a separate `InstancePool` type, but silently reusing a freed `*BuiltObject` pointer would flip `oldRoot.Freed()` back to `false` after another spawn, breaking callers holding object pointers across frames, and reusing string IDs implicitly would create ABA bugs on delayed `Free(id)` calls. Separating monotonic `Instantiate` from explicit opt-in `InstancePool` keeps general instancing safe while delivering 0-allocation steady state where games need it.
- **Changing `BuiltScene.Free` signature from `bool` to `error`**: matched the earlier issue sketch before motion behaviors landed on `main`, but `BuiltScene.Free(id string) bool` was already shipped, tested, and documented on `main`. Keeping `bool` avoids a breaking API change and matches `World.Remove` / `RemoveBody` / `RemoveTrigger` idempotent-removal conventions.
- **Rebuilding `Lights2D` and `Batches` from scratch on every `Instantiate`/`Free`**: simpler code, but full-scene rebuilds allocate on every spawn/destroy and scale linearly with total scene size. Incremental Z-order insertion (fast-path append plus batch-splitting rebuild via `batchPool` on mid-Z insert) and tracked light/occluder ownership keep common spawns O(1) and 0-allocation.

## Consequences

- **Benefits**: authored YAML prefabs/scenes can be spawned and freed at run time with full fidelity across rendering, 2D/3D physics, 2D lighting, 2D navigation, ECS components, and signals; `BuiltScene.Doc` stays valid for `Encode`, MCP inspection, and remote scene trees; `InstancePool` sustains 1000+ spawns/sec with 0 heap allocations per step.
- **Costs and known limits**: `InstancePool` pre-compiles common 2D runtime features (sprites, materials, 2D physics simple shapes, 2D lights, ECS entities/components, timers, and internal signal connections); prefabs with 3D physics, particle emitters, skeletal rigs, or navigation regions should use `BuiltScene.Instantiate`. Dynamic `navregion2d` / `nav_link` instancing or freeing re-bakes the 2D navmesh on that step, which allocates during navmesh updates (zero cost when instanced objects carry no nav components).

## Verification

`pkg/sceneformat/instance_test.go` covers `Instantiate`/`Free` with `Encode` round-trip, Z-order batch splitting, parented transforms and `Sync`, prefix derivation/collisions/monotonicity, ECS entity parenting and `ComponentType.Spawn` + `OnRemove`/`OnDestroy` ordering, `Signals.Add`/`Remove` state preservation, wildcard listeners, timers, `*ObjectDoc` rebinding after sibling `Free`, atomic rollback on every failure mode, static and runtime cycle/depth guards, deferred `Free` during `Update`/`Step`/`PhysicsScene.Step` plus `QueueFree`/`FlushFree`, runtime 2D/3D physics, 2D lights/occluders, 2D nav regions/links, and `TestInstancePoolSteadyStateZeroAllocs` (asserting `0.00` allocs/step at 1000 instances/sec under both normal and `-race` runs). `ExampleBuiltScene_Instantiate` in `pkg/sceneformat/example_test.go` demonstrates spawning a scene-file enemy on a built-in timer and freeing it on death.
