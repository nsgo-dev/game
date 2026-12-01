# Agent Note: Ship playable Cave Run builds with each release

Status: implemented

## Problem

`.github/workflows/release.yml` previously built and published only NSGo Game Editor installers. Evaluators could not download a runnable sample game from a GitHub Release without building from source, and `go run ./cmd/game release` was never exercised across all release targets on tagged releases.

Shipping Cave Run (`examples/caverun`) alongside the editor also introduces three operational constraints:

1. macOS signing and notarization cannot be copy-pasted across jobs without drifting from the editor job's keychain setup.
2. Android APKs built without a release keystore fall back to NSGo's generated `Android Debug` key, which breaks upgrades across releases and must never be published.
3. The release package privacy scanner (`internal/pkgscan`) previously refused `.apk` files as unknown package formats.

## Decision

- **Shared macOS signing composite action**: `.github/actions/macos-signing/action.yml` encapsulates Developer ID certificate import into a temporary keychain and App Store Connect notary key setup. Both the `editor` and `samples` jobs in `.github/workflows/release.yml` invoke it; `require-signing` is `true` for release and upload runs and `false` for pull-request dry runs.
- **`samples` job in `release.yml`**: Needs `meta` and builds `examples/caverun` through `go run ./cmd/game release` with `-channel none` (direct-download installers and archives without self-updater appcasts, because Cave Run has no `updates.key` and NSGo Game Editor owns `appcast-<target>.xml`), `-version <release version>`, and `-build-number <derived build number>` (using the monotonically increasing build number from [build number derivation](2026-11-28-editor-build-number-from-version.md) so Android `versionCode` increases on every release):
  - `depot-ubuntu-24.04-4`: `web,android_arm64,windows_x64,linux_x64`, prefetching `appimage-runtime-x86_64` via `.github/actions/nsgo-downloads`, signing the APK with `secrets.ANDROID_KEYSTORE` and `secrets.ANDROID_KEYSTORE_PASSWORD` (plus optional `secrets.ANDROID_KEY_PASSWORD` and `vars.ANDROID_KEY_ALIAS`), and attaching `CREDITS.md`.
  - `depot-macos-15`: `macos_arm64,macos_x64`, signed and notarized with the shared macOS signing action and verified with `codesign`, `xcrun stapler validate`, and `spctl`.
  - iOS is intentionally excluded because `.ipa` distribution requires TestFlight or App Store Connect rather than direct GitHub Release downloads.
  - Sample collection skips `install.sh` and `install.ps1` so NSGo Game Editor retains exclusive ownership of the top-level install scripts.
- **`game release` signing and version override flags**: `internal/releaseplan` and `internal/gamecli` accept `-version`, `-build-number`, `-sign`, `-keystore`, and `-key-alias` and forward them to `nsgo build` (resolving `-keystore` to an absolute path before `go -C` changes working directory and updating `Plan.AppVersion` so desktop binary verification locates the overridden output directory).
- **Pure-Go APK Signature Scheme v2 verification**: `tools/apkverify` verifies the ZIP EOCD, `APK Sig Block 42`, v2 signer cryptographic signature, and 1 MiB chunked content digest using only the Go standard library (matching `nsgo/cmd/nsgo/apk`, which writes v2-only signatures without requiring the Android SDK). By default it refuses any leaf certificate with `CN=Android Debug` and optionally pins `vars.ANDROID_SIGNING_CERT_SHA256`. Both the `samples` job (allowing debug keys only in PR `check` mode when secrets are absent) and the `release` job (unconditionally refusing debug keys before publishing) run `tools/apkverify`.
- **Privacy scanning for `.apk` packages**: `internal/pkgscan` unpacks `.apk` files as ZIP archives (extending [the real package scan](../bug-fix/2026-11-29-pkgscan-real-packages.md)), scanning both the `samples` staging directories on the build runner and all assembled release assets on the `release` runner.
- **Downloads table and docs**: The `release` job verifies no duplicate asset names, requires all Cave Run packages plus `CREDITS.md` and checksums, and adds a **Sample game (Cave Run)** section to the GitHub Release downloads table. `docs/en/shipping.md` and `docs/zh/shipping.md` document where to download the prebuilt sample packages.

## Alternatives considered

1. **Invoke `go tool nsgo build` directly in `samples` instead of `game release`**: avoids adding `-version`, `-build-number`, `-sign`, `-keystore`, and `-key-alias` to `game release`. Rejected because exercising `game release` across every target on every release tag is a core goal of shipping Cave Run, and users scripting CI with `game release` need those flags too.
2. **Use `jarsigner` or install Android SDK `apksigner` in CI to check the APK**: `jarsigner` checks only JAR v1 signatures, which NSGo does not write (minSdkVersion 28 uses APK Signature Scheme v2 exclusively), and installing Android build-tools adds slow downloads and external tooling to `depot-ubuntu-24.04-4`. A small stdlib-only Go verifier in `tools/apkverify` runs offline in milliseconds and checks the exact v2 signature and debug-certificate refusal rule.
3. **Inline macOS signing steps in `samples`**: faster to write once, but duplicates forty lines of security-sensitive keychain and notary-key handling that would drift from `editor`. Extracted into `.github/actions/macos-signing/action.yml` instead.

## Consequences

- **Benefits**: Every release ships downloadable, verified Cave Run builds across Web, Android, Windows, Linux, and macOS with `CREDITS.md` and checksums; `game release` is tested end to end across desktop, mobile, and web targets on every release; release publishing hard-fails if an Android release keystore is missing or a debug-signed APK ever reaches the publisher; and macOS signing setup has a single source of truth.
- **Costs**: Tagged releases and manual uploads now require `secrets.ANDROID_KEYSTORE` and `secrets.ANDROID_KEYSTORE_PASSWORD` in repository/organization secrets (optional `secrets.ANDROID_KEY_PASSWORD`, `vars.ANDROID_KEY_ALIAS`, `vars.ANDROID_SIGNING_CERT_SHA256`). Pull requests touching `release.yml` spend additional runner time building Cave Run on Linux and macOS in dry-run check mode.
- **Verification**: Unit tests in `internal/releaseplan`, `internal/gamecli`, `internal/pkgscan`, and `tools/apkverify`; local real-build verification of `game release` on `examples/caverun` followed by `pkgscan` and `apkverify`; `actionlint` against `.github/actionlint.yaml`; `go run ./tools/changelog check`; and `bun run verify-notes`.
