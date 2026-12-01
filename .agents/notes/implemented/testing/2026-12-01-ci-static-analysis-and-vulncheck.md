# Agent Note: CI static analysis and vulnerability scanning

Status: implemented

## Problem

After the root module gained sharded race-detector runs ([race detector CI job](../process/2026-11-29-race-ci-job.md)), `check.yml` still relied only on `gofmt`, `go tool nsgo check` (which runs `go vet`), and CodeQL. That left three defect classes uncovered on pull requests and on an unchanged `main` branch: reachable advisories in dependencies and the Go standard library (`govulncheck`), SSA-based nil-dereference and tautological-comparison bugs (`nilness`), and higher-level static defects such as dead error stores, deprecated cryptographic/archive APIs, and unconditional loop exits (`staticcheck`).

## Decision

`check.yml` adds three Linux Depot jobs — `govulncheck`, `staticcheck`, and `nilness` — all gated by `internal/ciscope` and required by the aggregate `Required CI` job. Each invokes a pinned tool version through `go run <pkg>@<version>` against both the root module and `tools/`, keeping analyzer dependencies out of `go.mod` and `go.sum`:

- `govulncheck` (`golang.org/x/vuln/cmd/govulncheck@v1.10.0`) on `depot-ubuntu-24.04`.
- `staticcheck` (`honnef.co/go/tools/cmd/staticcheck@v0.8.2`) on `depot-ubuntu-24.04-4`.
- `nilness` (`golang.org/x/tools/go/analysis/passes/nilness/cmd/nilness@v0.53.0`) on `depot-ubuntu-24.04-4`.

A dedicated `.github/workflows/vulncheck.yml` workflow repeats the same pinned `govulncheck` command on a weekly schedule (Monday 00:00 Asia/Tokyo / `0 15 * * 0` UTC) and via `workflow_dispatch`, so newly published advisories against an unchanged `main` branch are noticed without re-running the rest of `check.yml`.

Repository-root `staticcheck.conf` sets `checks = ["inherit", "-U1000"]`. `U1000` (unused identifiers) is disabled because the module spans six OS/architecture build targets while `staticcheck` runs on Linux alone, so platform-specific helpers would produce cross-target false positives. All other default checks (`SA*`, `S1*`, `ST1*`) remain enabled everywhere, including `_test.go` files; intentional repeated stateful calls in tests (such as consecutive `Tick`, `Undo`, or `Play` assertions) carry inline `//lint:ignore SA4000` directives stating why. `staticcheck` walks upward from each package directory, so the root `staticcheck.conf` also governs `tools/`.

## Alternatives considered

- **Declare `govulncheck`, `staticcheck`, and `nilness` as `tool` directives in `go.mod`:** adds large transitive module graphs (`golang.org/x/tools`, `honnef.co/go/tools`, `golang.org/x/vuln`) to the root module's `go.mod`/`go.sum`, polluting downstream dependency resolution and inflating module checksums. Pinned `go run <pkg>@<version>` achieves reproducible CI runs with zero `go.mod` impact.
- **Add a `schedule:` trigger directly to `check.yml`:** would trigger the entire Check workflow (five-target `nsgo check`, macOS iOS vet, `apidiff`, `staticcheck`, `nilness`) every week even though only the vulnerability database changes on an unchanged tree. A standalone `vulncheck.yml` mirrors `codeql.yml` and runs only `govulncheck`.
- **Disable `SA4000` globally in `staticcheck.conf`:** `staticcheck.conf` applies per directory rather than per file glob, so disabling `SA4000` globally would suppress real copy-paste comparison bugs in production code just for a handful of stateful test assertions. Keeping `SA4000` enabled and annotating the 10 intentional test sites with reasoned `//lint:ignore` comments preserves full coverage.
- **Run all three analyzers inside the existing `check` job:** `staticcheck` and `nilness` perform full-module SSA analysis and take several minutes each; giving each analyzer its own parallel job keeps wall-clock PR latency low and surfaces clear per-tool status checks.

## Consequences

- Every non-documentation pull request is checked by `govulncheck`, `staticcheck`, and `nilness` in parallel with `Build and vet`, `Build and vet (iOS)`, and `Exported API compatibility`, all rolling up into `Required CI`.
- Enabling `nilness` and `staticcheck` immediately caught two real defects on `main` (`pkg/assets/group.go` ignoring errors from `AddCustomSized` and `pkg/editor/editormcp/changes.go` always reporting `remove_component` as unchanged due to interface-boxed `bool != nil`) along with deprecated P-256 coordinate construction in `pkg/online/accounts/identity/oidc.go`.
- Updating analyzer versions requires editing the pinned version env vars in `.github/workflows/check.yml`, `.github/workflows/vulncheck.yml`, and `CONTRIBUTING.md`, and clearing any new diagnostics in the same pull request.
- `govulncheck` queries the Go vulnerability database over the network, so a transient `vuln.go.dev` outage can fail the job until retried.
