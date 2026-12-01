# Agent Note: Deterministic spawn director core, curves, shapes and template adoption

Status: implemented

## Problem

Each shooter and tower-defense template owned a different wave format and spawn loop (`towerdefense2d`, `fps3d`, `shmup2d`, and hardcoded formulas in `examples/starburst`). Designers could not reuse schedules across genres, the editor and `game check` had no schema for spawn files, endless modes lacked keyframed rate/mix/cap curves and per-kind budgets, and off-camera placement or live-enemy caps were reimplemented inconsistently.

## Decision

`pkg/spawn` defines a strict versioned YAML `Document` (`version: 1`, published schema `https://nsgo.games/schemas/spawn.v1.json`) supporting:

- **Named geometry and `spawnAt` shapes**: top-level `points` and `paths`, and `SpawnAt` specs with `kind: ring | point | path | rectEdge` (`RingPosition` and `RectEdgePosition`). Inline `point` entries accept an optional `step` offset per spawn in a group for formation lines without custom code. Setting both `ringRadius > 0` and `spawnAt` is refused.
- **Waves with clear conditions and reward hooks**: each `Wave` supports `at`, `clear` (`timed`, `allDead`, `called`), `duration` (timed waves only), `reward`, and `groups` with `delay`, `interval`, and `spawnAt`. `Director` tracks per-wave live counts (`SetWaveLive`, `SetLive(0)`), player-called waves (`CallWave`, `NextCalledWave`, `Spawning`, `WaveSpawning`), sequential countdown/intermission queries (`NextWaveIn`, `WaveActive`, `WaveCleared`, `AllWavesCleared`), and once-per-wave clear rewards (`DrainRewards`, `AppendRewards`).
- **Keyframed endless curves and budgets**: `Curve` defines piecewise-linear `rate(t)`, `mix(t)`, and optional `maxLive(t)` over strictly increasing `keyframes`, plus optional curve-level `maxLive` and per-kind `budgets` (`SetLiveKind`, `LiveKind`). `Director` integrates `rate(t)` analytically and solves the closed-form quadratic inverse `spawnTime(s)` for each spawn index using `internal/detmath` FMA-free arithmetic, so stepping at 30 Hz and 60 Hz with the same seed and inputs emits identical `Spawn` events with zero heap allocations per `AppendStep`.
- **Runtime overrides and replay state**: `Director.SetMaxLive` and `Director.SetMaxPerStep` remain runtime configuration outside `Director.State`; `SkipDue` drops backlogs across both waves and curves; `State` / `SetState` serialize full wave, curve, per-kind live, reward, and `random.State` snapshots with `omitempty` fields for backward compatibility.
- **Tooling and conformance**: `tools/gameschema` publishes `website/public/schemas/spawn.v1.json`; `pkg/tooling/assetcheck` validates `*.spawn.yaml` / `*.spawn.yml` in `game check`; and `pkg/spawn` runs `internal/formattest` and `internal/loaderrtest` conformance suites registered in `docs/{en,zh}/formats.md`. Template migrations (`towerdefense2d`, `fps3d`, `shmup2d`) land in a follow-up PR once this API is on `main` and `go.mod.tmpl` can pin the commit, because `.github/workflows/test.yml` builds every template with `GOWORK=off` against its pinned `github.com/nsgo-dev/game` version.

## Alternatives considered

### Step-by-step accumulator integration for curves (`acc += rate(elapsed) * dt`)

Integrating rate incrementally each step is simpler, but evaluating `rate` and `mix` at step boundaries causes 30 Hz and 60 Hz runs to sample different midpoints, drift across ramps, and diverge in RNG draw order. Exact analytical integration of the piecewise-linear curve with closed-form spawn-time inversion guarantees rate-independent determinism across 30 Hz and 60 Hz.

### Separate `SetLiveKind` vs. total-only per-kind budget

Interpreting `Curve.Budgets` purely as a lifetime spawn count would prevent survivors-likes from keeping at most N elite enemies alive at once; interpreting it purely as requiring external callbacks would fail if a game never updates per-kind counts. Incrementing `liveKind` on emit and letting games report deaths via `SetLiveKind` (and zeroing on `SetLive(0)`) serves both cases with one zero-allocation array.

### Migrate `towerdefense2d`, `fps3d`, and `shmup2d` in the same PR as the new `pkg/spawn` API

`.github/workflows/test.yml` tests every template with `GOWORK=off` against the `github.com/nsgo-dev/game` version pinned in `go.mod.tmpl`. Importing new `pkg/spawn` symbols (`ClearCalled`, `ClearAllDead`, `CallWave`, `SpawnAt`, `LoadFS`, `AllWavesCleared`, `NextWaveIn`, `AppendRewards`) in `template/*/template` before those symbols exist in a published commit on `main` fails that CI job. Migrating the templates once this PR lands and pinning `go.mod.tmpl` to the resulting commit keeps CI green.

### Let the director create entities or put runtime caps in `State`

Entity ownership differs across scene, ECS, and plain-struct games, so emitting plain `Spawn` events preserves the boundary. Runtime overrides (`SetMaxLive`, `SetMaxPerStep`) stay out of `State` so replay snapshots stay decoupled from difficulty/performance tuning.

## Consequences

- **Benefits**: Tower defense, 3D arena shooters, shmups, and survivors-like games share one strict, schema-validated, canonical YAML format and one zero-allocation, FMA-free, 30/60 Hz deterministic director. `game check` catches spawn file typos with line numbers before runtime.
- **Costs**: `Director.State` grew optional fields (`omitempty`) to preserve mid-run curve, called-wave, and reward state, and template adoption requires a follow-up pin bump PR once these symbols are published on `main`.
