# Agent Note: Template CI workflow and game new -ci

Status: implemented

## Problem

Projects created by `game new` or `nsgo init -template` shipped no continuous integration workflow, so every studio had to wire Go setup from `go.mod`, multi-OS `go tool nsgo test ./...`, project/scene/index/asset/replay gates, and tag-triggered macOS releases by hand. At the same time, two checks in the engine (`game assets -check` and `game replay ./...`) exit 1 when a freshly scaffolded project has no `assets:` section or no `*.replay.yaml` files yet, and GitHub Actions does not allow workflow-level `env` expressions in `runs-on`.

## Decision

Every project template (`template/template/`, `template/*/template/`, and `internal/gamecli/_templates/projects/*/`) ships a canonical `.github/workflows/ci.yml` matching `defaultCIWorkflowContent()` in `internal/gamecli/ci_workflow.go`, and `game new` adds `-ci=github|none` (default `github`, opting out with `-ci=none` strips `.github/workflows/ci.yml` and empty `.github/workflows`/`.github` directories). When `game new -from` copies a source directory without a workflow, `-ci=github` adds the canonical workflow without modifying the source's `origin.digest`. `internal/templateresidue` excludes `.github/` alongside `.vscode/` so `game check` never reports the shipped workflow as template residue.

The workflow defines three jobs:

- `check` on `${{ vars.RUNNER_LINUX || 'ubuntu-latest' }}`: runs `go tool game project check`, `go tool game check`, `go tool game index -check` (completing [Index freshness check](2026-11-29-index-check-1535.md)), conditionally runs `go tool game assets -check` when `game.yaml` declares a top-level `assets:` section, and conditionally runs `go tool game replay ./...` when non-hidden `*.replay.yaml` files exist (capturing `find` output in a variable instead of piping to `grep -q` so `set -o pipefail` cannot turn a `SIGPIPE` into a false negative).
- `test` across Linux, macOS, and Windows using `${{ vars.RUNNER_LINUX || 'ubuntu-latest' }}`, `${{ vars.RUNNER_MACOS || 'macos-latest' }}`, and `${{ vars.RUNNER_WINDOWS || 'windows-latest' }}`: installs Go from `go.mod` with module caching and runs `go tool nsgo test ./...`.
- `release` on `v*` tags after `check` and `test` pass, on `${{ vars.RUNNER_MACOS || 'macos-latest' }}` with `contents: write`: runs `go tool game release` and publishes `dist/releases/*` and `dist/CREDITS.md` (falling back to top-level `dist/*` files) with `gh release` using `GITHUB_TOKEN`.

`TestTemplateCIWorkflow` verifies every template's workflow against `defaultCIWorkflowContent()`, validates every `go tool game` and `go tool nsgo` subcommand, verb, and flag against the CLI definitions, and lints the workflow with `actionlint` (enforced in CI via `REQUIRE_ACTIONLINT=1` and pinned `actionlint` `v1.7.12`). `TestGeneratedProjectCIWorkflowRuns` and the `template-ci` job in `.github/workflows/test.yml` generate a real `platformer2d` project and execute the parsed workflow steps across Linux, macOS, and Windows.

## Alternatives considered

- **Generating `.github/workflows/ci.yml` only inside `game new` without committing it to `template/*/template/`**: avoids duplicating the file across templates, but leaves `nsgo init -template` without CI and diverges from how `.gitattributes`, `.gitignore`, `.vscode/launch.json`, and `AGENTS.md` are kept byte-identical between template modules and embedded copies.
- **Using workflow-level `env:` for runner labels**: rejected because GitHub Actions forbids the `env` context inside `jobs.<id>.runs-on`, which `actionlint` rejects immediately. Using repository Actions variables (`vars.RUNNER_LINUX`, `vars.RUNNER_MACOS`, `vars.RUNNER_WINDOWS`) with standard GitHub-hosted defaults passes `actionlint`, adds no extra config job latency, and lets teams switch runners without editing the workflow YAML.
- **Running `game assets -check` and `game replay ./...` unconditionally in the workflow**: rejected because both commands fail on projects without an `assets:` section or replay files, which would make every fresh template project red on its first push.
- **Using a third-party release action (`softprops/action-gh-release`)**: rejected in favor of the preinstalled `gh` CLI matching this repository's own `.github/workflows/release.yml`, keeping supply-chain dependencies to pinned `actions/checkout` and `actions/setup-go`.

## Consequences

- Every project created by `game new` or `nsgo init -template` starts with a green, `actionlint`-clean CI and release workflow that activates asset and replay gates automatically as soon as the project adds them, while `-ci=none` lets teams using another CI system opt out cleanly.
- Adding a new template requires copying `.github/workflows/ci.yml` with the rest of the template directory, enforced by `TestTemplateRegistry`, `TestTemplateCIWorkflow`, and `TestTemplatesMatchTemplateModules`.
- Updating the canonical workflow touches all 18 templates and their embedded copies, and is automatically verified end-to-end by `TestTemplateCIWorkflow`, `TestGeneratedProjectCIWorkflowRuns`, and CI's `template-ci` job.
