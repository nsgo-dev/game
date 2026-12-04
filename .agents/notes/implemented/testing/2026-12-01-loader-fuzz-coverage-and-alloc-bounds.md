# Agent Note: Shared allocation-bounded fuzz harness and remaining loader fuzz targets

Status: implemented

## Problem

After [Loader fuzz coverage](2026-11-29-fuzz-loaders-1514.md) and [localization loader fuzzing](../architecture/2026-11-29-fuzz-l10n-1553.md), about twenty-six exported and wire-level loaders across third-party formats (`ParseTiledWorld`, `DecodeCubemapHDR`, `LoadEventsFromGLTFExtras`, `LoadMeshLibraryFromGLTF`), authored YAML/JSON/Yarn formats (`Catalog.LoadJSON`, `ParseTouchLayout`, `ParseScreen`, `ParseBehaviorTree`, `ParseGOAP`, `ParseUtility`, `ParseYarn`, `ParseGridMap`, `ParseTerrain`, `ParseFoliage`, `voxel.Parse`, `ParseLightProbeGrid`, `DecodeChunk`, `ParseStateMachine`, `LoadEventsSidecar`, `ParseConflict`, `playtest.ParseConfig`, `playtest.ParseReport`), and program-written/wire formats (`save.Store.Load`, `entities.LoadWorld`, `readWSFrame`, `parseSealed`) still had no fuzz target or were not mutated in the `quality.yml` `fuzz` job. Checking only for panics also misses allocation bombs triggered by small malformed headers.

## Decision

Introduce a shared internal test package `internal/fuzztest` providing:

- `MeasureAlloc`, `AllocBound`, and `CheckAlloc`: measure cumulative heap allocations (`runtime.MemStats.TotalAlloc`) for each fuzz call and fail if allocations exceed `uint64(inputLen)*mult + floor` (default `256` bytes per input byte plus an `8 MiB` floor, with larger bounds for HDR cubemaps and sparse ECS snapshots).
- `SeedGlob`: loads seed files from each package's `testdata` globs and fails immediately if a glob matches zero files or cannot be read.
- `RoundTripYAML`: runs `parse` under `CheckAlloc` and verifies `encode -> parse -> encode` determinism for every YAML document accepted by the parser.

Add fuzz targets using `internal/fuzztest` for every remaining loader listed in #1553, upgrade the existing `pkg/l10n` (`FuzzParseYAML`) and `pkg/tooling/hotreload` (`FuzzParseMaterialRoundTrip`) targets to use `fuzztest.RoundTripYAML`, and add explicit `go tool nsgo test ... -- -run=^$ -fuzz=^...$ -fuzztime=10s` steps for all twenty-eight targets in `.github/workflows/quality.yml` (raising the `fuzz` job timeout from 15 to 25 minutes).

## Alternatives considered

- **Per-package inline allocation helpers**: avoids adding a new internal package, but duplicates `runtime.MemStats` overflow-safe math, glob seeding, and canonical YAML round-trip boilerplate across 16 packages. Rejected in favor of `internal/fuzztest`, matching the existing `internal/formattest` and `internal/loaderrtest` conventions.
- **Dynamic fuzz target discovery script in CI**: would automatically pick up future `Fuzz*` functions without workflow edits, but requires a broader matrix and scheduling contract because the repository holds nearly 200 `Fuzz*` functions (many of them geometry/physics/renderer property fuzzers rather than input loaders). Rejected for this change to stay consistent with [Loader fuzz coverage](2026-11-29-fuzz-loaders-1514.md), which keeps explicit loader steps in `quality.yml`.
- **`runtime/metrics` instead of `runtime.ReadMemStats`**: avoids per-iteration stop-the-world pauses, but `runtime.ReadMemStats` flushes per-P `mcache` counters deterministically on every call and matches the repository's existing `FuzzDecodeHDR` and `FuzzDecodeWAV` allocation checks.

## Consequences

- **Benefits**: every authored, third-party, save, and wire loader listed in #1553 now replays its seed corpus on `go tool nsgo test`, checks bounded heap allocation, verifies canonical round-trips for YAML/encodable formats, and is mutated for 10 s in CI's `quality.yml` `fuzz` job.
- **Costs**: adding 28 explicit 10-second fuzz steps extends the `quality.yml` `fuzz` job runtime by ~5 minutes (now bounded by `timeout-minutes: 25`), and newly added loaders still require an entry in `quality.yml`. The explicit steps are now `<package> <FuzzName>` lines in a four-leg `fuzz` matrix, guarded by `TestQualityFuzzTargets` ([one vet target per VM and sharded fuzzing](../process/2026-12-04-ios-vet-with-ipa-budget-and-parallel-lanes.md)).
- **Verification**: `go tool nsgo check`, `go tool nsgo test ./internal/fuzztest`, seed-corpus runs across all 17 packages, 3-second mutation runs (`-fuzztime=3s`) on every added and updated fuzz target (zero crashers found), `go tool nsgo test ./internal/repocheck`, and `bun run verify-notes`.
