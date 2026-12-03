# Agent Note: Inventory per-stack data, atomic exchanges, recipe books and crafting queues

Status: implemented

## Problem

Survival, crafting, farming and RPG games need four inventory capabilities that the initial slot container and single-container `inventory.Craft` ([2026-11-29-inventory-crafting.md](2026-11-29-inventory-crafting.md)) could not express:

1. Per-instance stack metadata (tool durability, fish quality, watering-can level, custom item names) that stays synchronized across `Move`, `Split`, `Transfer`, `Equip`/`Unequip` and saves without letting stacks with distinct state merge.
2. Multi-container atomic exchanges (such as consuming from backpack plus nearby chest into backpack) with exact dry-run diagnostics (`Missing` inputs and `Unfit` outputs) and deterministic stack-preference ordering.
3. A versioned, lossless YAML crafting recipe format with item and hierarchical tag inputs, station tags, craft durations, unlock keys and a published draft-07 JSON Schema.
4. A savable timed crafting queue that advances deterministically on the fixed simulation loop and optionally runs on the wall clock across app absences via `pkg/idle`'s `idle.Jobs`.

## Decision

Extend `pkg/inventory` with four composable layers while preserving backward compatibility for `inventory.Recipe`, `inventory.Craft`, existing item catalogs (`version: 1` and `version: 2`) and existing JSON snapshots without per-stack data:

- **Per-stack data (`ItemDef.Data`, `Stack.Data`, `SlotState.Data`, `EquippedState.Data`)**: Items optionally declare typed `DataField` entries (`type`: `"number"` default or `"string"`, optional finite `min`/`max`, optional `default`). `Stack.Data` (`StackData`, a `map[string]DataValue`) is validated against `ItemDef.Data` on `AddWithData`, `SetData`, `SetDataField` and `Restore`, cloned on `Split`, `Slot`, `Slots` and `RemoveAt`, preserved across `MoveTo`, `Transfer`, `Equip`/`Unequip` and content migration, and omitted from JSON/YAML when empty so saves without data remain byte-identical. Stacks merge if and only if `Item` and `Data` are equal.
- **Multi-container `Exchange` and `Plan`**: `Exchange` deduplicates container pointers across `From` and `To` (defaulting `To` to `From`), clones each unique container into a shadow copy, schedules exact-item inputs before overlapping tag inputs (`ItemDef.HasTag`), orders candidate slots via optional `CompareSlots` (defaulting to container order, last slot backwards), simulates output placement after input removal so freed slots count, and commits all shadow slots atomically in `Apply()` only when both `Plan.Missing` and `Plan.Unfit` are empty.
- **Versioned recipe book (`RecipeFormatVersion = 1`, `Book`, `RecipeDef`, `RecipeBookDoc`)**: `ParseRecipes` enforces `KnownFields(true)`, refuses explicit `count: 0`, `time: 0s`, duplicate IDs, missing/wrong versions and trailing YAML documents, and pairs with `Book.Encode` for byte-identical 2-space YAML round-trips. `RecipeSchema` and `tools/gameschema` publish the draft-07 schema at `https://nsgo.games/schemas/recipes.v1.json`. `Book.Craftable` matches station tags hierarchically via `tags.MatchesName` and computes exact craftable counts (sequential shadow simulation for small bounds, binary search for large counts).
- **Crafting `Queue` (`QueueStateVersion = 1`, `QueueState`, `CraftOrder`)**: Consumes inputs atomically at `Enqueue`/`EnqueueAt` and stores coalesced `Refund` stacks (preserving resolved item IDs and `StackData` from tag inputs) for atomic `Cancel` refunds. Completed orders wait in `Completed` until `Collect`/`CollectOne` fits them into destination containers, preventing item loss on full bags. Real-time queues (`NewRealtimeQueue` / `NewQueueWithJobs`) schedule cumulative serial durations in `idle.Jobs` so multiple queued orders finish in order while closed, inherit clock-rewind protection and trusted `idle.TimeSource` support, shift trailing orders on `SpeedUp`/`Cancel`, and persist `idle.JobsState` inside `QueueState`. A real-time queue owns its `idle.Jobs` exclusively (`Sync` collects every finished job, `Restore`/`SavePart` replace the whole schedule), and restoring refuses a state whose pending orders have no job in the saved schedule, because such orders could never finish.

### Save and recipe format contracts

- **Item catalog (`items.yaml`)**: Existing `version: 1` and `version: 2` files remain valid and byte-identical; optional `items[].data.<field>` declares `{type, min, max, default}`.
- **Container & equipment snapshots**: `SlotState` and `EquippedState` gain `"data"` (`omitempty`), encoding `DataValue` as JSON numbers or strings with sorted map keys.
- **Recipe book (`recipes.yaml`, `RecipeFormatVersion = 1`)**: Top-level `version: 1` and `recipes: [...]`; each recipe has `id`, optional `name`, `description`, `station`, `time` (Go duration string), `unlock`, non-empty `inputs` (`item` xor `tag`, optional `count >= 1`) and non-empty `outputs` (`item`, optional `count >= 1`, optional `data`).
- **Crafting queue state (`QueueStateVersion = 1`)**: Strict JSON/YAML object with `version: 1`, `nextId >= 1`, optional `pending`, `completed` (with human-readable Go duration strings for `duration`/`remaining`, `refund`, `outputs`) and optional `jobs` (`idle.JobsState`).

## Alternatives considered

1. **Keeping `Stack` comparable via a pointer `*StackData` or opaque handle instead of `StackData` map**: Preserving `==` comparability on `Stack` would prevent pointer-based deep value equality (two equal maps at different addresses would compare `!=`), invite accidental aliasing, and fight idiomatic Go map access requested by #1520. Because `pkg/inventory` is experimental, adding `Stack.Data` as a map with `Stack.Equal` and recording the change in `changelog.d/` gives clean value semantics and explicit equality.
2. **Replacing `inventory.Recipe` in place (`Inputs []Stack` -> `[]Ingredient`)**: Changing `Recipe.Inputs` would break existing callers and prevent `template/rpg2d` (pinned to an earlier module commit in `go.mod.tmpl`) from compiling against both its pinned dependency and workspace HEAD. Naming the YAML recipe book entry `RecipeDef` (matching `ItemDef` in `Catalog`) keeps `inventory.Recipe` and `inventory.Craft` intact while delegating `Craft` through `Exchange`.
3. **Tracking only the head order in `idle.Jobs` for real-time queues**: Advancing a serial queue one job at a time inside `idle.Jobs` cannot finish multiple queued crafts across a single offline absence because `idle.Jobs.Collect(now)` advances `Seen` to `now` before the second order would start. Scheduling every pending order in `idle.Jobs` with its cumulative serial duration lets one `Sync(now)` collect all offline completions in exact finish order while `SpeedUp` and `Cancel` shift trailing orders.

## Consequences

- **Benefits**: Games get validated per-stack data, multi-container atomic exchanges with exact diagnostics, byte-identical YAML recipe books with JSON Schema validation, fixed-loop and offline-capable crafting queues, and atomic forging in `rpg2d`.
- **Costs**: `Stack` is no longer comparable with `==`/`!=` (callers use `Stack.Equal`); `pkg/inventory` now imports `pkg/idle` (both experimental, headless, and cycle-free); `Container.Slot`/`Slots` clone `StackData` maps when non-empty to prevent external mutation.
