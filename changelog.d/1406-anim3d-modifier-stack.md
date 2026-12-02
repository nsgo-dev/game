### Added

- `game/pkg/anim3d`: added `Rig` (`NewRig`, `NewRigFromBones`), `SolveCCD`, `LookAt` (yaw/pitch limits, smoothing, twist preservation), `TwoBoneIK` (pose-level IK with pole bone and twist preservation), `ChainIK` (`FABRIK` / `CCD` with `JointLimit`), `FootPlacement` (ray-callback pelvis shift, leg IK, and ground-normal foot alignment independent of `physics3d`), and YAML `modifiers` binding on `Graph` (`ApplyModifiers`, `SetModifierTarget`, `SetFootPlacementRay`) with zero allocations per step (#1406).
- `game/pkg/resource`: added optional `Modifiers` (`lookAt`, `twoBoneIK`, `chainIK`, `footPlacement`) section and strict validation to `AnimGraph` (#1406).

### Changed

- `game/pkg/anim3d`: updated `Modifier`, `PoseModifierFunc`, `NewModifierStack(rig, modifiers...)`, and `ModifierStack.Apply(pose, modelWorld)` / `ApplyStep` to bind against `*Rig`, reuse preallocated stack buffers for zero allocations per step, and address targets by bone name (#1406).
