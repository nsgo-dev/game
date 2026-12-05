# Agent Note: CI makes nsgo's pinned downloads ready before nsgo build

Status: implemented

## Problem

`nsgo build` downloads a few files it bundles, each pinned by URL and SHA-256: the AppImage runtimes for every Linux target with installers (`appImageRuntimes` in NSGo's `cmd/nsgo/appimage.go`), Sparkle for macOS and WinSparkle for Windows when a project has updates (`sparkleRelease`, `winSparkleRelease` in `cmd/nsgo/updates.go`). `pinned.fetch` in `cmd/nsgo/updates.go` uses a file already in `os.UserCacheDir()/nsgo/downloads/<name>` when its SHA-256 matches, and otherwise makes one GET and fails the build on any answer but 200, without a retry. CI runners start with an empty cache, so every Linux build made a live request to GitHub's release storage. On 2026-11-30 and 2026-12-01 GitHub answered `618` for `runtime-x86_64` and failed `Build the coop2d template (linux_x64)` and `Verify release build tag strips debug code` on pull requests 2699, 2703, 2704 and 2716, none of which touched the build.

## Decision

- `.github/actions/nsgo-downloads` is a composite action that every job running a build which fetches a pin calls after setting up Go: `template-servers` (linux_x64) in `test.yml`, `release-build-tag` in `examples.yml`, and each `editor` matrix entry in `release.yml`, which names its pins in a `downloads` matrix field.
- The action restores nsgo's download directory from the Actions cache under a key of the runner's OS and architecture, the NSGo version in the given go.mod and the requested pins, runs `prefetch.sh`, and saves the directory at once on a miss, so a build that fails later still leaves the files for the next run.
- `prefetch.sh` keeps a file whose SHA-256 matches and fetches a missing one with `curl --retry-all-errors`, which also retries the HTTP errors plain `--retry` treats as permanent, checks the SHA-256 and moves it to the name nsgo looks for. nsgo checks the SHA-256 again when it reads the file.
- `prefetch.sh` holds a copy of the pins and checks each against the NSGo source of the version in use. An NSGo update that moves a pin fails the step with the pin to change, instead of quietly going back to nsgo's single request.
- Dependabot keeps the action pins under `.github/actions` current, as it does for the workflows.

## Alternatives considered

- **Only `actions/cache` on the directory, with nsgo filling it**: a cache miss (a new NSGo version, an evicted entry, a pull request's first run on a new key) still depends on nsgo's single request, and `actions/cache` saves only after a successful job.
- **Retry the whole build step**: retries the tests and the compile along with the download, and hides a real build failure behind a second attempt.
- **Read the pins out of the NSGo source instead of copying them**: the pins are unexported variables in package main laid out as Go literals, so the script would parse Go source with patterns that break on a reformat. The copy is checked against the source, which gives the same safety.
- **Fix it in NSGo**: the right long-term place (a retry in `pinned.fetch`), filed upstream; CI needs to stop failing before an NSGo release carries it.

## Consequences

- A build finds its pinned files in the cache, or fetched with retries, before nsgo runs; a transient answer from GitHub's release storage costs a retry, not a failed job.
- Moving NSGo to a version with new pins needs a change to `prefetch.sh`, which the version's first CI run names.
- Builds that fetch a pin outside these jobs (a developer's machine, a template's own CI) still depend on nsgo's single request until NSGo retries.
