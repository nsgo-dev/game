### Added

- `pkg/ktx2`: direct block-to-block transcoders from UASTC 4x4 (to ASTC 4x4 losslessly, BC7 modes 1/2/3/5/6/7, ETC2 RGB8/RGBA8, BC1, and BC3) and BasisLZ/ETC1S (to ETC2 RGB8 losslessly, ETC2 RGBA8, BC1, BC3, BC7, and ASTC 4x4), speeding up 1024×1024 UASTC transcoding by 17–60× natively and 25–39× on `js/wasm` (#1483).
- `pkg/ktx2`: `Texture.NewTranscoder` and `Transcoder.Step(budget)` for incremental, time-budgeted block transcoding across frames (#1483).
- `pkg/render3d`: `StartLoadKTX2`, `KTX2Loader`, and `KTX2Asset` for incremental multi-frame KTX2 transcoding and GPU upload (#1483).
- `pkg/assets`: `Stepper`, `SteppedLoader`, `DefaultStepBudget`, `WithStepBudget`, and `Group.AddStepped` so asset groups can drive incremental loaders (such as `render3d.StartLoadKTX2`) across frames without stalling single-threaded `js/wasm` pages (#1483).
