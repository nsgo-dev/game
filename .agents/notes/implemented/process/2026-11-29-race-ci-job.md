# Agent Note: Race detector CI job

Status: implemented

## Problem

The default test workflow did not run the root module under Go's race detector, leaving concurrent editor and runtime regressions to manual diagnosis.

## Decision

The test workflow adds a Linux Depot job that runs the root module under `-race`, while the existing platform and template jobs remain unchanged.

The job is a matrix of shards. `pkg/editor`'s tests do not use `t.Parallel` and take about 40 minutes under `-race` on a 4-vCPU runner, far over `go test`'s default 10-minute `-timeout` per test binary, which is what killed the first runs (`panic: test timed out after 10m0s`; no test was stuck, the running one was 6 seconds in). `nsgo test`'s own `-timeout` flag only bounds a test on a `-target`; headless runs take `go test`'s, which `nsgo test` forwards after `--`. So one shard tests every package but `pkg/editor`, and five shards test `pkg/editor` split by test name (`-run=^Test([0-9]|[A-C])`, `^Test[D-L]`, `^Test[M-P]`, `^Test[Q-S]`, and a last shard that `-skip`s all of those, so a test whose name fits no range, an example or a fuzz seed still runs). Each shard passes `-timeout=25m` explicitly under a 35-minute job limit.

## Alternatives considered

Raising `-timeout` to about an hour on the single job is the one-line fix, but every pull request would wait 45 minutes or more for the race result, and the job limit would sit just above a duration that grows with each editor test. Making `pkg/editor`'s 1,176 tests parallel would cut the time without shards, but none use `t.Parallel` today and each would need auditing for process-wide state first (`t.Setenv`, which `t.Parallel` refuses, appears in some), which is a test-suite change rather than a CI fix. Replacing the normal tests with race tests would make every platform job slower and would not cover the existing macOS matrix. A GitHub-hosted runner would violate the repository's Depot runner policy.

## Consequences

Race failures become required pull-request feedback for the root module. Tools, templates, and platform-specific jobs remain covered by their existing workflows. Static analysis and vulnerability scanning are covered alongside this in [CI static analysis and vulnerability scanning](../testing/2026-12-01-ci-static-analysis-and-vulncheck.md).
