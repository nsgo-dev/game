### Added

- `game/pkg/modding`: added declarative game mod-surface API (`Surface`, `EventSpec`, `FieldSpec`, `PrefabSpec`, `StateKeySpec`, `SoundSpec`, `SlotSpec`, `ModuleSpec`, `SampleModSpec`, `ParseSurface`, `EncodeSurface`, `Surface.ManagerOptions`), tailored TypeScript declaration and v2 JSON Schema generation (`RenderGameAPIDTS`, `ModManifestSchemaV2`, `WriteSDK`, `HandleSDKEnv`), offline mod validation (`CheckModDir`), and live disk hot-reload helper (`AttachDevMod`) (#1542).
- `game/pkg/modding/modtest`: added a headless mod test harness (`Harness`) and declarative `mod.test.yaml` test suite format and runner (`Suite`, `ParseSuite`, `EncodeSuite`, `RunSuite`, `RunFile`) (#1542).
- `game/cmd/game`: added `game mod` with `sdk`, `new`, `check`, `test`, `pack`, and `run` subcommands for mod authors, plus shell completion and CLI reference documentation (#1542).
- `examples/caverun`: made Cave Run moddable on desktop (compiled out on web/mobile to preserve package size budgets), exporting its mod kit in CI and verifying its sample mod with `game mod check` and `game mod test` (#1542).
- Docs: added the player-focused modding guide (`docs/en/modding-for-players.md` and `docs/zh/modding-for-players.md`) (#1542).
