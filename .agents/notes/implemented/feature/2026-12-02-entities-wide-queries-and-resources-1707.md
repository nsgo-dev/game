# Agent Note: Wide entity queries, optional filters, and typed world resources in snapshots

Status: implemented

## Problem

Earlier work on #1707 and #1727 landed `Each4` ([four-component entity queries](2026-11-28-entities-each4.md)), `Each2Opt` ([optional entity query components](2026-11-30-entities-optional-query-1707.md)), and `Each1Without`–`Each3Without` ([entity query exclusion](2026-11-30-entities-query-exclusion-1727.md)), leaving three gaps:

1. Systems needing five or six components, single- or three-required-component optional queries, or exclusion filters composed with wide/optional queries still had to fall back to per-entity `Get` calls or manual checks.
2. Hand-maintaining each query width and filter combination risks subtle drift across `iterDepth` tracking, hook deferral, smallest-store selection, and destroy-during-iteration indexing.
3. World-level simulation state (score, wave number, RNG state) lived outside `World` and was excluded from `WorldSnapshot`, so `SaveWorld`/`LoadWorld`, `SavePart`, and rollback `Restore` could diverge between entities and shared simulation state.

## Decision

### Query code generation (`tools/entitiesgen` -> `pkg/entities/query_gen.go`)

One template in `tools/entitiesgen/main.go` (invoked via `//go:generate` in `pkg/entities/query.go`) generates `pkg/entities/query_gen.go` covering:

- Wide queries: `Each4`, `Each5`, `Each6`
- Wide exclusion queries: `Each4Without`, `Each5Without`, `Each6Without`
- Optional queries (trailing `*Opt`, `nil` when absent): `Each1Opt`, `Each2Opt`, `Each3Opt`
- Optional exclusion queries: `Each1OptWithout`, `Each2OptWithout`, `Each3OptWithout`

Every generated query obeys the same contract:

- Returns immediately on a nil callback, nil/disposed world, or any missing/empty required store.
- Increments `iterDepth` on every required store plus the optional and exclusion stores when non-nil, increments `w.queryDepth`, and flushes deferred hooks on return.
- Drives iteration from the smallest required store (earliest type parameter on ties) via a pointer to that store's dense slice header (`driverDense *[]Entity`) so swap-removes during `World.Destroy(e)` are observed without a per-iteration closure or switch, short-circuits sparse lookups on first miss, and allocates zero bytes.

### Typed world resources (`pkg/entities/resource.go`)

`World` stores typed resources in `resources map[typeKey]anyResource` backed by `*resourceSlot[T]`, reusing the zero-reflection `typeKeyOf[T]()` mechanism:

- `SetResource` inserts or overwrites a typed value `T` in place (zero allocations on steady-state overwrite).
- `Resource` returns `(*T, bool)` pointing directly to the stored value (zero allocations).
- `RemoveResource` deletes the entry for `T`.
- `World.Clear()` preserves `w.resources` (clearing level entities keeps run-level state); `World.Reset()` and `World.Dispose()` clear `w.resources` while `Reset` retains registered resource codecs.

### `WorldSnapshot.Resources` format and atomic restore contract

`WorldSnapshot` adds an optional slice field:

```go
type WorldSnapshot struct {
	Entities  []EntitySnapshot   `json:"entities"`
	Resources []ResourceSnapshot `json:"resources,omitempty"`
}

type ResourceSnapshot struct {
	Name string          `json:"name"`
	Data json.RawMessage `json:"data"`
}
```

- `RegisterResourceCodec` mirrors `RegisterCodec`, rejecting nil/disposed worlds, empty or whitespace-only names (`ErrEmptyCodecName`), duplicate resource names, and duplicate Go types (`ErrDuplicateCodec`). Resource codec names live in a namespace independent from component codec names.
- `World.Snapshot()` emits only registered resources that are currently set, sorted in ascending codec-name order. When none are set, `Resources` is `nil` and `omitempty` preserves the exact legacy `{"entities":[...]}` JSON output.
- `World.prepareRestore(snap)` validates and decodes all entities, components, and resources into a staging `*World` before `commitRestore` mutates `w`. Empty or duplicate resource names fail with `ErrInvalidSnapshot`, unregistered resource names fail with `ErrUnknownCodec`, and invalid JSON fails with a `*loaderr.Error` pointing to `resources[i].name` or `resources[i].data` (so `LoadWorld` reports exact file/line/field locations and falls back to `.bak` on refused primaries).
- `commitRestore` atomically swaps `w.resources = tmp.resources` alongside `w.stores` and entity/generation state. If any entity, component, or resource fails validation or decoding, both existing entities and existing resources remain untouched. Resources omitted from `snap` (including legacy snapshots without `"resources"` and `SavePart` resets) are cleared on commit, matching how `Restore` clears omitted component stores so rollback never leaves stale state behind.

## Alternatives considered

### Per-driver loop copies in `query_gen.go` vs `driverDense *[]Entity`

Generating a separate loop per required store eliminates one `denseIndex` lookup on the driver store, but expands `Each6` and `Each6Without` into six loops per instantiated type tuple (larger generated file and compiled code size). Pointing `driverDense` at the winning store's dense slice header keeps one compact loop per function, still short-circuits remaining store checks, beats `Each3` + `Get` cleanly at zero allocations, and keeps `examples/caverun` unaffected because no `init()` hooks are introduced.

### Encoding `WorldSnapshot.Resources` as `map[string]json.RawMessage` vs `[]ResourceSnapshot`

A JSON object map is more compact, but Go's `json.Unmarshal` silently keeps only the last value on duplicate keys, and `loaderr` field paths work uniformly with indexed slices matching `Entities` and `Components`. A sorted `[]ResourceSnapshot` slice gives deterministic order, catches duplicate resource names explicitly, and matches `ComponentSnapshot`.

### Preserving unregistered resources across `Restore` vs replacing `w.resources`

Keeping unregistered resources on `Restore` would let runtime-only handles survive a rollback if callers stored them as resources, but would diverge from `World.Restore`'s established contract for unregistered components (all omitted stores are cleared on `commitRestore`) and would leave forgotten resources behind on rollback or `SavePart` reset. Replacing `w.resources = tmp.resources` keeps entity and resource restore semantics identical; transient external handles stay outside `World` or are re-attached explicitly.

### Keeping `Each2Opt` with 2 type params `[A, B]` instead of `[A, B, Opt]`

`Each2Opt[A, B, C]` already shipped on `main` with two required components and one trailing optional component, matching `EachNWithout` where `N` counts required components. Changing its arity would be a breaking API change; adding `Each1Opt[A, Opt]` and `Each3Opt[A, B, C, Opt]` keeps the established `EachNOpt` convention consistent and backward-compatible.

## Consequences

- Benefits: allocation-free queries cover 1–6 required components, optional trailing components (1–3 required), and exclusion filters from one maintainable template; save files, `SavePart`, and rollback snapshots now capture both entities and shared simulation state atomically with full `loaderr` diagnostics and backup fallback.
- Costs: `pkg/entities` gains a `go:generate` dependency on `tools/entitiesgen` when adding query shapes, and `World.Restore` clears any unregistered world resources present before the restore.

## Verification

- `GOFLAGS=-race go tool nsgo test ./pkg/entities` (wide intersections across rotated smallest stores, duplicate type args, destroy-during-iteration, hook deferral, zero allocs across all generated queries and resource updates, resource `Clear`/`Reset`/`Dispose` lifecycle, deterministic sorted snapshot JSON, legacy snapshot compatibility, atomic failure isolation, rollback, `SavePart`, and `loaderr` backup fallback).
- `BenchmarkEach4` vs `BenchmarkEach3PlusGet` (`-benchmem`) confirming 0 B/op and 0 allocs/op.
- `go tool nsgo check ./pkg/entities` (native and `-target web`), `staticcheck`, `apidiffcheck`, `changelog check`, `verify-notes`, and `internal/repocheck`.
