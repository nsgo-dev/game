### Changed

- `website`: publish the latest release tag's docs, API reference and `llms.txt` at the site's root so import paths and `@latest` commands resolve against the latest release, and publish unreleased `main` under `/next/` with a localized unreleased banner across all languages (#1557).
- `internal/apiref`: bump the `api.json` format to version 2, adding `moduleVersion` on `Reference` and per-package `status` (`stable` or `experimental`, from `docs/en/stability.md`), displayed on every API reference page and verified by `website/scripts/check-api.ts` (#1557).

### Fixed

- `docs`: replace the broken `github.com/nsgo-dev/game/pkg/vehicle` import path in `docs/en/vehicle3d.md` and `docs/zh/vehicle3d.md` with `github.com/nsgo-dev/game/pkg/vehicle3d`, and check documented import paths with `go list` in CI (#1557).
