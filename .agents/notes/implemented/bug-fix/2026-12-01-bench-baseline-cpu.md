# Agent Note: Compare benchmark times only on the processor the baseline names

Status: implemented

## Problem

The Quality workflow's Performance baselines job runs `go tool game bench` against `benchmarks/baseline.yaml` and `benchmarks/hpa-baseline.yaml`, which hold absolute ns/op with a 25% limit. The runner label `depot-ubuntu-24.04-4` hands out two processors: an AMD EPYC 9R45 96-Core Processor, on which the baselines were recorded, and an Intel Xeon 6975P-C, on which the same commit measures 35-85% slower (`BenchmarkBatchRecord/atlas/n=1000` about 66 us against 100 us, `BenchmarkTilemapDrawVisible1000x1000` about 37 us against 68 us, `BenchmarkLoadAtlas`). Identical code on main alternated between passing and failing, and the run of PR #2693 that printed `/proc/cpuinfo` failed on the Xeon. The one retry `game bench` makes for an ns/op-only failure (see `2026-11-28-deterministic-performance-checks.md`) does not help, because the retry runs on the same slower machine.

## Decision

A baseline names the processor its times were measured on in an optional `cpu` key, the name go test prints on its `cpu:` header line. `bench.Baseline.CPU` holds it, `Encode` writes it after `note` and leaves it out when empty, and `Validate` refuses a name with surrounding spaces or a control character. The format stays at version 1: a file without `cpu` reads and behaves as before.

`bench.ParseOutput` returns a `bench.Run` with the processor read from the `cpu:` header and the medians as before; headers that name different processors leave `Run.CPU` empty. `bench.Evaluate` and `bench.EvaluateStrict` take that `Run`: when the baseline names a CPU and the run names another one or none, ns/op and its change are reported but never count as a regression, `Report.TimesNotCompared` is set, and `Report.String` prints a line with both names. B/op and allocs/op do not depend on the processor and are held to their limits on every run. `Baseline.Update` takes the `Run` and records its CPU, so `game bench -update` writes the processor it measured on.

`nsgo test` prints only its own summary, which drops go test's package-level header lines (`cmd/nsgo/test.go` in NSGo v0.4.0 keeps them as package output and shows them only for a failed package), so `game bench` now runs `nsgo test -json` and reads go test's event stream from standard output, joining the output events back into go test's text before `ParseOutput` reads it. The summary on standard error is still passed through for people watching the run.

Both checked-in baselines name `AMD EPYC 9R45 96-Core Processor`; their numbers and limits are unchanged. The workflow keeps the step that prints the runner's CPU.

## Alternatives considered

- **Normalize against a reference benchmark**: divide every time by a calibration benchmark measured in the same run, which would keep a time check on every processor. Rejected for now because the slowdown on the Xeon is not uniform (35% for one benchmark, 85% for another), so a single ratio would still fail some and hide real regressions in others, and choosing the reference is a decision of its own.
- **Raise `max_regression_pct.ns_per_op` to about 100%**: one line and no code. Rejected because it gives up most of the time check on the EPYC too, where the 25% limit catches real regressions.
- **Pin the job to a runner label with a single processor model**: would keep comparisons exact. Rejected because the repository runs every job on Depot's three declared labels and none of them promises a processor model.
- **Read the processor from the host in `game bench` (`/proc/cpuinfo`, `sysctl machdep.cpu.brand_string`) instead of from go test's header**: avoids switching to `nsgo test -json`. Rejected because it needs code per operating system that has to reproduce exactly the name go test prints, and `-in` results recorded elsewhere would still be read without a processor; the header is what the measurement itself reports.

## Consequences

- **Benefits**: a run on a processor other than the baseline's no longer fails on time, and says so with both names; allocation regressions still fail everywhere; `-in` files of `go test -bench` output carry their processor too.
- **Costs and known limits**: on a processor other than the baseline's, a real time regression goes unnoticed until a run lands on the baseline's processor. `-update` records the run's processor for the whole file, so a partial update on another machine relabels times it did not measure; record a baseline's benchmarks in one run. `Evaluate`, `EvaluateStrict`, `Update` and `ParseOutput` changed signatures, which the experimental `tooling/bench` package allows. If Depot's label stops handing out the EPYC, times are never compared until a baseline is recorded again on the new processor.
- Superseded in CI by [holding times to the base commit measured on the same machine](2026-12-01-bench-against-base-commit.md): machines that name this same processor still differ by up to 28%, so the Performance baselines job now runs `game bench -against`, which compares ns/op on any processor; this rule still applies to `game bench` without `-against`.
- Related: `2026-11-28-bench-parse-gomaxprocs-suffix.md` noted that `nsgo test` prints no `cpu:` header, which is why `game bench` now reads the `-json` stream; `2026-11-28-benchmark-strict-1662.md` covers `-strict`, which is unchanged.

## Testing

- `pkg/tooling/bench/bench_test.go`: `TestEvaluateComparesTimesOnlyOnTheBaselineCPU` (60% slower on the Xeon or an unnamed CPU passes with the explanation, B/op and allocs/op regressions still fail, the baseline's CPU still fails on ns/op, a baseline without `cpu` compares as before), `TestParseOutputReadsTheCPUHeader`, `TestValidateRefusesACPUThatIsNotOneLine`, and the round trip of a sample file with `cpu`.
- `internal/gamecli/bench_test.go`: `TestBenchComparesTimesOnlyOnTheBaselineCPU` through the command with a fake `nsgo test -json` stream and with `-in`, and `TestBenchUpdateWritesAndMergesTheBaseline` for the recorded `cpu`.
- `go tool game bench -baseline benchmarks/hpa-baseline.yaml -bench 'Benchmark(AStar|HPA)1024$' -count 1 ./pkg/pathfind` on an Apple M1 Max reads the processor from the real `nsgo test -json` stream and reports ns/op as not compared.
