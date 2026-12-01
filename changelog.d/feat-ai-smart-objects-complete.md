### Added

- `pkg/ai`: spatial-hash indexing, concurrency safety, hierarchical gameplay-tag matching (`SmartObject.Tags`, `SmartTagQuery`, `SmartQuery.Filter`), slot `Facing`/`Params`/`Lease`, `Unregister`, `SetPosition`, `SlotWorldPose`, `ClaimWithTimeout`/`Step`, `ReleaseAll`, `ClaimedBy`, and behavior-tree actions `FindSmartObjectAction`, `ClaimSlotAction`, and `UseSlotAction` (`find_smart_object`, `claim_slot`, `use_slot` via `SmartObjectActions`) (#1726).
- `pkg/ai/smart3d`: experimental 3D smart-object slot registry on `math3d.Vec3` and `math3d.Quat` (#1726).
- `pkg/sceneformat`: built-in `smart_object` scene component (`FieldSmartSlots`, `SmartSlotDoc`, `ExtractSmartObject`, `ExtractSmartObjects`, `PopulateSmartObjects`) with strict validation, canonical YAML encoding, JSON Schema support, and `game check` tag validation (#1726).
- `pkg/editor`: 2D viewport overlays and draggable slot-offset/facing handles (`Handle2DSmartSlot`, `Handle2DSmartSlotFacing`) plus undoable `PlaceSmartObject`/`AddSmartSlot`/`RemoveSmartSlot` and Inspector controls for `smart_object` components (#1726).
- `template/rpg2d`: Hollowbrook town benches authored with `smart_object` slots and used by ambient townsfolk and player resting (#1726).
