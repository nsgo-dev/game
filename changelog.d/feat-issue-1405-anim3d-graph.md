### Added

- `game/pkg/anim3d`: added YAML 3D animation graph loading and runtime evaluation (`LoadGraph`, `ParseGraph`, `BuildGraph`, `Graph`) compiling transition conditions with `animclip.CompileCondition`, resolving clips by glTF animation name and bone masks by skin bone name with file-and-line errors, plus `OneShot`, `TimeScale`, `TimeSeek`, `AddNode`, `BlendNode`, `StateMachine.Travel`, and parameter path addressing (#1405).
- `game/pkg/tooling/assetcheck`: `game check` now validates `*.animgraph.yaml` / `*.animgraph.yml` files against their referenced glTF models (#1405).

### Changed

- `game/pkg/resource`: extended `AnimGraph` with `blend2d`, `blend`, `add`, `timeScale`, `timeSeek`, per-bone `AnimGraphMask.Bones` weights (making `AnimGraphMask` non-comparable), layer/state options, `Library.AnimGraph`, and `Library.Source` (#1405).
