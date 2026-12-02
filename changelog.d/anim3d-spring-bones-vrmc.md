### Added

- `game/gltf`: parse and validate the VRM 1.0 `VRMC_springBone` extension (`specVersion: "1.0"`, plus `VRMC_springBone_extended_collider` plane and inside sphere/capsule colliders) via `Document.SpringBone`, preserving root `Document.Extensions` and refusing unknown extension versions (#1407).
- `game/anim3d`: deterministic, zero-allocation fixed-step Verlet spring-bone simulator (`SpringBones`, `SpringBonesFromGLTF`, `SphereCollider`, `CapsuleCollider`, `PlaneCollider`, collider groups, per-joint `SpringJoint` overrides, `RotationAxis` hinge constraints, `Center` bone simulation space, `SetWind`, `Reset`, and `ModifierStack` integration) plus `springBones` modifier support in `*.animgraph.yaml` (`resource.AnimGraphSpringBones`, `Graph.SetSpringWind`) (#1407).

### Changed

- `game/anim3d`: `NewSpringBones` now binds to a `*Rig` (`NewSpringBones(rig, chains...)`), and `SpringCollider` is now an interface implemented by `SphereCollider`, `CapsuleCollider`, and `PlaneCollider` (#1407).
