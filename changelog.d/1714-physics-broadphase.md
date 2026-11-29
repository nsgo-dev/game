### Changed

- `game/physics`: `RigidWorld.Step` skips the broadphase sort when the bodies' boxes are already in X order, and `pkg/physics` gains 10,000-body sparse and static benchmarks beside the 2,000-box pile (#1714).
