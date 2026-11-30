### Fixed

- `ci`: pull requests run the exported API check again, and an incompatible change to an experimental package needs a bullet naming it under `### Changed` or `### Removed` in a `changelog.d` fragment, since `CHANGELOG.md` no longer excuses it; the release job lists incompatible changes in the release notes instead of failing (#1556).
- `postfx`: the effects-chain feature sample shows the real `postfx` chain and `Chain.Reference` calls and is linked from the postfx guide (#1709).
