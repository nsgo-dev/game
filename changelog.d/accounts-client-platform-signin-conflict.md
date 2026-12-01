### Added

- `game/pkg/online/liveops`: extended `Account` with `AutoGuest` single-flight guest creation on first `Token` call, `CreateGuest`, `SignInIdentity`, `SignInWithApple`, `LinkWithApple`, `SignInMiniProgram`, `LinkMiniProgram`, `ResolveConflict` (`KeepCurrent` / `SwitchToExisting`) with `Current` and `Existing` profiles on `*AccountConflict`, reactive `ProfileSignal` / `CurrentProfile` / `SignedIn` signals, `OnSignedOut` (`SignOutExplicit`, `SignOutSessionRevoked`, `SignOutAppleRevoked`), automatic `core.AppleCredentialRevoked` checks on launch and foreground resume, and typed `accounts` error mappings (#1653).

### Changed

- `game/pkg/online/liveops`: extended `AccountConflict` with `Current` and `Existing` `accounts.Profile` fields and `AccountOptions` with callback options (`OnSignedOut`, `MiniProgramProvider`, `Now`), making those structs non-comparable (#1653).
