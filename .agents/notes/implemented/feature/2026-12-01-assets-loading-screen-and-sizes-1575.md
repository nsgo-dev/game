# Agent Note: Byte-Weighted Asset Progress, Manifest Sizes, and LoadingScreen Recovery

Status: implemented

## Problem

`pkg/assets` previously measured `Group.Progress` by file count (`loaded / total`), discarded all already-loaded assets whenever one item failed, had no default per-item retry for transient network errors outside `WithRemote` (which defaulted `Retries` to `0`), and rendered a hardcoded English `LoadingScreen` that flashed on fast loads, showed raw `err.Error()` strings on failure with no `Retry` button, and gave no stall feedback. No project template loaded its data through `assets.Manager` and `LoadingScreen`.

## Decision

### Manifest sizes and byte-weighted progress

`pkg/tooling/manifest.Scan` records each file's byte size (`Entry.Size` via `os.Stat`), and `manifest.Generate` emits a deterministic `var Sizes = map[string]int64` map sorted alongside `All` (reserving `"Sizes"` in identifier assignment). Because `Sizes` is part of the generated Go manifest, `assetbuild` now marks the manifest target stale/built whenever an asset inside its input directory changes size.

`assets.WithSizes(map[string]int64)` registers expected sizes on `Manager` (normalized by URI). `Manager` also falls back to `RemoteManifest` sizes automatically when `WithRemote` is configured, and `remoteLoader` streams chunk progress through `fetchBytesProgress` for active `Group` loads.

At the start of `Group.Load`, `prepareWeights` fixes a weight for every spec in the group:
- Sized items receive their expected byte count as weight; `Group.BytesTotal()` exposes the sum of known expected bytes from the start of the load, and `Group.BytesLoaded()` advances reactively.
- In a mixed group containing both sized and unsized items, each unsized item receives the average size of the sized items as a fixed fallback weight so total weight never changes mid-load and `Group.Progress()` stays strictly monotonic while large sized assets still dominate small ones.
- When no item in a group has a known positive size, every item receives weight `1` (pure count fallback) and `BytesTotal()` / `BytesLoaded()` stay `0`.

### Partial retention on failure and per-item network retry

`Group.failLoad` keeps already-loaded items (and their memory tracker entries) on non-budget failures so calling `Group.Load` again (including via the **Retry** button) skips `loadedSpecs` and fetches only the missing items. In-flight reads are still cancelled promptly, and `*MemoryBudgetError` failures, `Group.Release()`, `Group.Reset()`, and scope disposal still release and untrack all assets immediately.

`Group` wraps file and remote reads with per-item exponential backoff retry (`DefaultItemRetries = 2`, `DefaultItemRetryBackoff = 200ms`, configurable via `assets.WithRetry`) for transient network errors (`net.Error`, `*url.Error`, HTTP 429/5xx, `io.ErrUnexpectedEOF`, and browser `fetch` network rejections), skipping retries for missing-file (`core.ErrAssetNotFound` / `fs.ErrNotExist` / HTTP 404), integrity mismatch, budget, parse, and cancellation errors, and avoiding double-retries when `RemoteOptions.Retries > 0`.

### LoadingScreen pacing, localization, and error UI

`LoadingScreen` / `LoadingScreenProps` add `Text LoadingText` (`DefaultLoadingText()`), `ShowDelay` (default `300ms`), `MinDisplay` (default `300ms`), and `StallAfter` (default `5s`); negative durations disable each timer. The default view stays unmounted until `ShowDelay` elapses (preventing flashes on fast loads), reveals immediately on error, stays visible for at least `MinDisplay` once shown before invoking `OnReady`, displays `Text.StillLoading` when no progress arrives for `StallAfter`, and on failure renders a classified player message (offline, not found, or general) with **Retry** and **Details** / **Hide details** buttons. `OnReady` still fires at most once per mount, while `OnError` fires per failed attempt so Retry can recover. Custom `Render` / `View` functions retain immediate reactive rendering.

### Template adoption (`tap2d`)

`template/tap2d/template` moves `difficulty.yaml` from `//go:embed` into `resources/data/difficulty.yaml` and loads it through `assets.Manager` + `assets.LoadingScreen` with a localized `loading.title` string, using only `pkg/assets` symbols already present in the template's pinned `go.mod.tmpl` so both workspace (`GOWORK=on`) and pinned-module (`GOWORK=off`) template tests pass on host and web targets.

## Alternatives considered

- **Growing `BytesTotal` as items finish decoding (using `Group.ByteProgress`)**: Rejected for `Group.Progress` because discovering sizes only after each item loads makes progress jump backward or stall at 95% on a large trailing file. `Group.ByteProgress()` remains unchanged for decoded-memory inspection, while `BytesLoaded()` / `BytesTotal()` use pre-known manifest/remote sizes.
- **Writing a separate YAML sizes sidecar beside `manifest_gen.go`**: Rejected because `game assets` already generates `manifest_gen.go` with `All`; adding `Sizes` to the same generated Go file requires zero runtime file I/O, stays compile-time checked, and integrates with `assets.WithSizes(genassets.Sizes)` in one line.
- **Unconditionally releasing all loaded items on group failure and relying only on `RemoteCache`**: Rejected because local `resources/` assets on the web, decoded sounds, and parsed custom data are not stored in `RemoteCache`, and re-decoding already-loaded items wastes bandwidth and time on Retry.

## Consequences

- **Benefits**: Byte-weighted progress eliminates misleading 95%-stuck bars on mixed-size groups; fast loads no longer flash a loading screen; flaky networks recover automatically per item or via Retry without re-downloading loaded items; players see localized messages instead of raw Go errors; `tap2d` exercises the `resources/` + `LoadingScreen` path in template and web tests.
- **Costs**: Changing the byte size of a built asset now updates `manifest_gen.go` (expected, since `Sizes` must stay current); callers that abandon a failed group without retrying should call `Group.Release()` (or let the scope dispose) to free retained partial assets.
- **Verification**: Unit and race tests in `pkg/tooling/manifest`, `pkg/tooling/assetbuild`, `pkg/assets` (including mixed-size monotonicity, remote streaming, fast-load suppression, `MinDisplay`, stall notice, Retry partial retention, error classification, per-item backoff, and macOS screenshot capture), `internal/gamecli` template parity, and `template/tap2d/template` tests under `GOWORK=on`, `GOWORK=off`, and `-target web`.
