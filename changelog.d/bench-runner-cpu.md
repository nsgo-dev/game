### Changed

- `tooling/bench`: a baseline may name the processor its times were measured on in `cpu`, and `game bench -update` records it from go test's `cpu:` line. On another processor, or one the run does not name, ns/op is reported but not held to its limit, and the report says which two processors differ; B/op and allocs/op are checked on every run. `ParseOutput` returns a `bench.Run` with the processor, and `Evaluate`, `EvaluateStrict` and `Baseline.Update` take one.

### Fixed

- The Performance baselines check no longer fails when CI lands on a slower processor than the one `benchmarks/baseline.yaml` and `benchmarks/hpa-baseline.yaml` were recorded on (#2693).
