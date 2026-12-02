### Added

- `game/pkg/online/eos`: bind the desktop Epic Online Services C SDK (`EOSSDK-Win64-Shipping.dll`, `libEOSSDK-Linux-Shipping.so`, `libEOSSDK-Mac-Shipping.dylib`) via `purego` with no cgo (`ErrUnavailable` stub on non-desktop targets), add `Open`/`Current`/`OnClose` with automatic display-frame ticking, launcher exchange-code and Developer Authentication Tool (`AuthFromArgs`, `Config.WithArgs`, `AuthDriver`), `StatsDriver` (`IngestStat`), `RichPresenceDriver` (`SetRichPresence`, `ClearPresence`), and pure-Go `FakeDriver` (#1770).
- `game/pkg/project`: add optional `eos` section in `game.yaml` (`productId`, `sandboxId`, `deploymentId`, `clientId`, `clientSecret`, `productName`, `productVersion`, `encryptionKey`, `disableOverlay`) and `File.EOSConfig()` (#1770).
- `game/pkg/online/achievements`: add `Epic` service, `EpicTarget` (`platforms.epic`), `EOS(cx, platform)` stat-backed `Reporter`, and automatic desktop `Epic` selection in `ServiceFor` and `SignIn` when a shared `eos.Platform` is open (#1770).
- `game/pkg/online/leaderboard`: add `ProviderEpic`, `EpicBoard` (`epic`), `WithEOSPlatform`, and automatic desktop `ProviderEpic` selection in `ProviderFor` and `Service` for stat-backed score submission and global/friends queries (#1770).
- `game/pkg/online/presence`: add `Epic` rich presence provider (`NewEpic`, `EpicConfig`) publishing rich text, join info and presence data through `eos.Platform` (#1770).

### Changed

- `game/pkg/online/eos`: add internal synchronization and close-subscriber state to `Platform` for thread-safe lifecycle handling, making `Platform` non-comparable (#1770).
- `game/pkg/online/achievements`: bump `CurrentVersion` from 2 to 3 (`MinVersion = 1`, `ProgressVersion = 1`) to gate `platforms.epic` (`EpicTarget`) while keeping version 1 and 2 files lossless (#1770).
- `game/pkg/online/leaderboard`: bump `CurrentVersion` from 2 to 3 (`MinVersion = 1`) to gate `epic` (`EpicBoard`) while keeping version 1 and 2 catalogs lossless (#1770).
