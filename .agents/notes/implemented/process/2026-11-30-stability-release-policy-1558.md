# Agent Note: Stability and release version policy

Status: implemented

## Problem

Package moves, NSGo types in stable signatures, experimental status visibility in Go doc comments, and release steps were either split across issues (such as closed issue #39) or left implicit. Package documentation could disagree with the bilingual stability table, and cutting a release depended on manually editing dozens of version references across READMEs, the editor manifest, and template `go.mod.tmpl` files.

## Decision

- `docs/en/stability.md` and `docs/zh/stability.md` define package moves (a stable package keeps its old import path for at least one minor release as a `Deprecated:` forwarding package of type aliases and wrappers; an experimental package may move in a minor release with a `### Changed` bullet and an `internal/repocheck/api-moves.yaml` entry) and NSGo types in stable signatures (breaking for that package, using aliases/wrappers where Go allows and listing every affected package and identifier under `### Changed` where Go cannot). Both pages link to `docs/<lang>/releasing.md` in place of `#39`.
- Every experimental package starts its package doc comment with `Package <name> is experimental:` (or `Command <cmd> is experimental:` for `cmd/`) and links `https://nsgo.games/docs/stability/`. `TestStabilityTable` in `internal/repocheck/stability_test.go` enforces that opening sentence and link for every experimental package (failing on missing or detached comments too) and fails if a stable package still carries `is experimental:`.
- `docs/en/releasing.md` and `docs/zh/releasing.md` (linked from `stability.md` and `CONTRIBUTING.md`) document the end-to-end release checklist, and `go run ./tools/changelog bump X.Y.Z` plans all rewrites before writing so a failure leaves the tree unchanged. It updates `README.md`, `.github/readme/README.*.md` (anchored to the `game` column), `cmd/editor/nsgo.yaml`, and every `go.mod.tmpl` under `template/` and `internal/gamecli/_templates/`. `docs/en/index.md` and `docs/zh/index.md` hold no release version (`#1557`), and the website reads the version from Git tags ([2026-12-01-website-release-version-from-tags.md](2026-12-01-website-release-version-from-tags.md)).

## Alternatives considered

- Keeping version edits as a manual checklist was familiar, but it already allowed release files and template pins to drift and could not be tested mechanically.
- Showing package stability only on the website would leave `go doc` and pkg.go.dev without status context, so the package doc comments and stability table are checked together in `TestStabilityTable`.
- Letting `tools/changelog bump` walk the whole repository root for `go.mod.tmpl` was simpler, but it risked touching sibling Git worktrees (`.worktrees/`) or test fixtures; scoping the walk to `template/` and `internal/gamecli/_templates/` avoids unintended edits.

## Consequences

- **Benefits**: Release preparation has one atomic version-bump command with exact per-file tests, `go doc` and pkg.go.dev match the website's stability table (including `cmd/*` commands), and promoting a package to stable cannot accidentally leave an experimental banner behind.
- **Costs**: Adding a new experimental package requires the opening stability sentence in its package doc comment, and adding a new release-versioned file outside the four managed families requires updating `tools/changelog/main.go` and its tests.
