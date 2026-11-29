### Fixed

- `resource`: music, animation sound and clip keys, animgraph and theme style files that name missing clips or states, use an unknown transition point, layer mode, parameter type or style box kind, or carry a NaN tempo, nested event arguments or an invalid color are refused with the field at fault; theme style box borders are a `{width, color}` stroke and variations may set a font, as #1422 specifies.
- `save`: with `WithSeal`, a save whose `seal` field was removed is refused as tampered instead of loading; set `SealOptions.AcceptUnsealed` while upgrading saves written before sealing (#1655).
- `save`: a full disk under `FileBackend` and a full storage under `SettingsStore.Save` now match `ErrStorageFull` like `StorageBackend` saves do (#1569).
- `save`: `DiagnosticError` gives `not_found`, `storage_full`, `missing_migration` and `tampered` their own codes instead of `unknown` or `corrupt`.
