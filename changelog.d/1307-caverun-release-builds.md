### Added

- `release` / `examples/caverun`: each GitHub Release now attaches playable Cave Run builds for Web (`.zip`), Android (`arm64` `.apk`, signed with the release keystore so newer releases install over earlier ones), Windows (`x64` installer), Linux (`x64` `.deb`, `.pkg.tar.gz`, and `.AppImage`), and macOS (`arm64` and `x64` signed and notarized `.dmg`), plus `CREDITS.md` and SHA-256 checksums, linked from a new Sample game section in the release downloads table (#1307).
- `game release`: added `-version`, `-build-number`, `-sign`, `-keystore`, and `-key-alias` override flags to forward release versioning and signing settings to `nsgo build` (#1307).
