# Agent Note: Web startup budget format and CI gate

Status: implemented

## Problem

Package size budgets (`benchmarks/*-budget.json`) and steady-state benchmarks (`benchmarks/baseline.yaml`) do not catch startup regressions caused by larger first-load payloads, uncompressed web delivery, heavy `init()` work, or delayed first render/interactivity. Release builds also strip `internal/startuptime`, so release startup must be measured from outside the Wasm module using the browser's real navigation clock.

## Decision

Store the web startup budget in `benchmarks/startup-budget.json` and enforce it on every full CI run through a `starburst-web-startup-budget` job in `.github/workflows/quality.yml` (on `depot-ubuntu-24.04-4`), wired into `required.needs`.

The repo-only tool `tools/startupcheck` implements:

- Strict JSON budget parsing (`DecodeBudget` / `LoadBudget`) and deterministic encoding (`EncodeBudget`), refusing unknown fields, unsupported schema versions, invalid platforms, non-positive limits, or a `max_first_playable_ms` below `max_first_frame_ms`.
- Strict measurement parsing and mark-ordering enforcement (`first_frame_ms > 0` and `first_playable_ms >= first_frame_ms`), plus text, JSON, and GitHub-flavored Markdown reporting for `$GITHUB_STEP_SUMMARY`.
- A local static server (`-serve <dir>`) that serves precompressed `.br` and `.gz` sidecars with `Content-Type: application/wasm`, `Content-Encoding`, `Vary: Accept-Encoding`, and `Cache-Control: no-store`, mirroring production CDN delivery documented in `docs/en/small-downloads.md`.
- A Playwright headless Chromium harness (`tools/startupcheck/measure-web.mjs`) that disables HTTP caching, throttles the session via CDP `Network.emulateNetworkConditions` to `network_profile` (`slow-4g`: 200,000 B/s down, 93,750 B/s up, 150 ms RTT), records `first_frame_ms` when `[data-testid="arena-canvas"]` completes a painted animation frame and `first_playable_ms` when Starburst's HUD and controls are painted, and then clicks `[data-testid="btn-pause"]` to confirm interactivity without inflating the recorded timestamps.

### Budget file format (`benchmarks/startup-budget.json`)

```json
{
  "version": 1,
  "target": "examples/starburst",
  "platform": "web",
  "network_profile": {
    "name": "slow-4g",
    "download_bps": 200000,
    "upload_bps": 93750,
    "latency_ms": 150
  },
  "max_first_frame_ms": 29000,
  "max_first_playable_ms": 30000,
  "note": "..."
}
```

- `version` must be `1`.
- `platform` accepts `"web"` or `"android"` (Android emulator enforcement is deferred until issue #1306 lands).
- `max_first_frame_ms` and `max_first_playable_ms` are measured in milliseconds from browser navigation start (`performance.timeOrigin`).

See [Startup timings in development builds](../feature/2026-11-30-game-startup-timing.md) for the companion in-process development telemetry. The budget is refreshed when the current main baseline changes materially. The current 30.67 s first-frame and 30.69 s first-playable measurements use 5.68 MiB Brotli output, with limits of 38.5 s and 39 s preserving the original approximately 25% CI headroom.

## Alternatives considered

- **Measure startup from a dev build using `internal/startuptime` inside the browser**: Dev builds omit `-tags release` and `-ldflags="-s -w"`, inflating `.wasm` size and download time far above what players receive and leaving release-only startup behavior untested. Rejected in favor of measuring the real `game release -target web` bundle from the browser side.
- **Serve uncompressed `.wasm` during the slow-4G check**: Starburst's uncompressed `.wasm` is ~22 MiB (~110 s at 1.6 Mbps), which neither matches production CDN hosting nor keeps CI jobs fast. Serving the `.wasm.br` copy `nsgo build -target web` already emits brings the baseline to ~23.1 s while still catching payload growth directly.
- **Add a new public `pkg/perf` package**: Rejected because the repository layout ([repository layout](../architecture/2026-11-27-repository-layout-2.md)) removed `pkg/perf`; dev startup timing belongs in `pkg/tooling/gamedebug` and the repo-only CI runner belongs in `tools/startupcheck`.

## Consequences

- **Benefits**: Every pull request touching code builds Starburst's real web release bundle, verifies Brotli-negotiated slow-4G first frame and first playable timings, verifies interactive HUD input, and publishes a Markdown table in `$GITHUB_STEP_SUMMARY`.
- **Costs**: `quality.yml` adds one Chromium-backed job (~1–2 minutes including Playwright Chromium install and ~31 s slow-4G load). The budget includes ~25% headroom over the current baseline to absorb Depot runner CPU and headless Chromium scheduling variance without flakes.

## Verification

- `cd tools && go tool nsgo test ./startupcheck` tests strict JSON decoding (unknown fields, wrong version, invalid network profiles, non-monotonic limits), deterministic round-trip encoding, mark ordering enforcement, Markdown/text/JSON reports, CLI exit codes, repository `benchmarks/startup-budget.json` validity, and HTTP `.br`/`.gz`/identity negotiation.
- End-to-end local verification built Starburst with `go run ./cmd/game release -target web`, ran `measure-web.mjs` under slow-4G throttling against headless Chrome (`23,074 ms` first frame / `23,093 ms` first playable, `4.33 MiB` `br`), and checked the Markdown report via `go run ./tools/startupcheck -markdown`.
