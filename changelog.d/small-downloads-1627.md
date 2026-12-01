### Added

- Add bilingual guidance for small downloads and fast starts (`docs/en/small-downloads.md`, `docs/zh/small-downloads.md`), covering `resources/` vs `//go:embed`, first and background `assets.Manager` groups behind `assets.LoadingScreen`, `mobile.exclude_resources`, DLC and remote assets, `web.offline`, custom `nsgo.js` download progress bars (`onProgress`), `game assets` audio settings and size budgets (#1627).

### Changed

- Expand the web shipping guide and asset guide with `web.offline`, `.wasm.br`/`.wasm.gz` precompression, `onProgress` download-bar customization and the `//go:embed` vs `resources/` trade-off, and align audio format recommendations and `-budget-mb` flag descriptions in the package-size-budget guide (#1627).
