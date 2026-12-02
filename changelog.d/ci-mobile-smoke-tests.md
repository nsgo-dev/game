### Added

- CI & examples: added on-target mobile smoke tests (`TestMobileSmoke`) for Cave Run (`examples/caverun`) and Star Catcher (`examples/tutorial/ch09-ship`) and wired `mobile-smoke-ios` (`depot-macos-15`) and `mobile-smoke-android` (`depot-ubuntu-24.04-4`) jobs into `.github/workflows/examples.yml` with screenshot artifacts and guaranteed emulator/simulator cleanup (#1306).
- CI & examples: fixed Android smoke runs to use one explicit AVD directory for `avdmanager`, the emulator, and the cache.
