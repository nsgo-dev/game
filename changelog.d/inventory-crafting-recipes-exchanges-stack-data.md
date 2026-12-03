### Added

- `game/inventory`: add catalog-declared per-stack `Data` fields (`DataField`, `DataKind`, `DataValue`, `StackData`) with `AddWithData`, `AddAllWithData`, `RoomWithData`, `SetData`, `SetDataField` and `Equipment.EquippedStack` / `SetData` / `SetDataField`, preserved across `Move`, `Split`, `Transfer`, `Equip`/`Unequip` and snapshots without merging unequal data (#1520).
- `game/inventory`: add multi-container atomic `Exchange` with `Plan` (reporting exact `Missing` inputs and `Unfit` outputs), `Ingredient` matching by item ID or hierarchical tag, and optional `CompareSlots` slot preference (#1520).
- `game/inventory`: add versioned YAML crafting recipe books (`Book`, `RecipeDef`, `ParseRecipes`, `NewBook`, `Book.Encode`, `Book.Craftable`, `Book.CraftableUnlocked`, `Book.MaxCrafts`, `Book.ValidateCatalog`, `Book.ValidateTags`, `RecipeSchema`, published at `recipes.v1.json`) and timed/offline crafting queues (`Queue`, `CraftOrder`, `QueueState`, `NewQueue`, `NewRealtimeQueue`, `NewQueueWithJobs`, `Queue.SavePart`) backed optionally by `idle.Jobs` (#1520).
- `rpg2d` template: craft the iron sword atomically at Bram's forge via `<<craft iron-sword>>` and `inventory.Craft` (#1520).

### Changed

- `game/inventory`: `Stack` now includes optional per-stack `Data` (`StackData`), making `Stack` non-comparable with `==`; compare stacks with `Stack.Equal` and update `SlotState`/`EquippedState` snapshots to include `"data"` when non-empty (#1520).
