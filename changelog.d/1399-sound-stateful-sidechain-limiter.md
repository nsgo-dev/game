### Added

- `game/pkg/sound`: every built-in bus effect now implements `StatefulBusEffect` with zero heap allocations per audio block in `SoftwareMixer`, plus `SidechainCompressor`, `SidechainEffectInstance`, `SoftwareMixer.MixBuses` / `ResetSidechain`, `LookaheadLimiter` (5ms lookahead, 4x Lanczos-4 true-peak safe with `releaseMs`), and `EQBandKind` (`EQBandPeaking`, `EQBandLowShelf`, `EQBandHighShelf`) (#1399).
- `game/pkg/resource` and `game/pkg/project`: `compressor.sidechain` (with missing-bus and cycle validation), `limiter.releaseMs`, `eq.bands[].kind`, `BusLayout.ApplySoftware`, and `File.ConfigureSoftwareMixer`, plus limiter `releaseMs` editing in `game/pkg/editor` (#1399).
