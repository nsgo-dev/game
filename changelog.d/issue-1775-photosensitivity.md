### Added

- `game/pkg/sprite`: added `Effect.ReduceFlashes`, `Batch.ReduceFlashes`, and `ReducedFlashStrength` (`0.2`) so per-sprite flashes and silhouettes soften into low-contrast tints and desaturate saturated reds under the player's Reduce Flashes preference (#1775).
- `game/pkg/particles`: added `Emitter.ReduceFlashes`, `Emitter3D.ReduceFlashes`, `ReducedFlashAlpha` (`0.25`), and `MaxReducedBurstsPerSecond` (`3`) so strobe-like bursts stay within three bursts per simulated second, cap particle opacity, and desaturate saturated reds under Reduce Flashes (#1775).
- `game/pkg/gametest`: added streaming `Photosensitivity` (`NewPhotosensitivity`, `Add`, `AddDrawing`, `AssertGoldenAt`, `Assert`), `AssertPhotosensitivity`, `EnvFlashRecording`, `EnvFlashFPS`, saturated-red flash detection (`red_flash`), 20% screen-area flash thresholds, and horizontal-plus-vertical stripe detection (#1775).
- `game/cmd/game`: added `game check flashes <recording>` to analyze PNG frame sequences, single PNG images, and `.replay.yaml` recordings (headlessly against `-scene` or through project tests) for photosensitive flashes and stripe patterns (#1775).

### Changed

- `game/pkg/postfx`: `Flash.Trigger` now attenuates peaks proportionally (up to 50%) when triggered while a previous flash on the same `Flash` or shared `FlashLimiter` is still fading; calling `Flash.Stop` clears the active fade (#1775).
