### Added

- `game/pkg/progression`: add versioned multi-pack level `Manifest` (`ParseManifest`/`EncodeManifest`, JSON Schema `progression.v1.json`) with l10n names, file references, bidirectional `StarThresholds` (`higher`/`lower`), pack and level `UnlockRule`s (`after`, `stars`, `owned`, `from`), and stable-ID `Progress` (`Record`, `Best`, `Stars`, `Unlocked`, `Next`, `PackTotals`, commutative cloud `Merge`, and `save.Store` persistence) (#1524).
- `game/pkg/gameui`: add `LevelSelect` built on `ScrollList` with `LevelLocked`/`LevelCurrent`/`LevelDone` tiles, vector star ratings, `SetPack`, and `JumpToCurrent` (#1524).
