# Agent Note: Strict benchmark baseline checks

Status: implemented

## Problem

The benchmark gate evaluated only names already listed in `benchmarks/baseline.yaml` and listed other measured benchmarks as informational output. A newly added benchmark could run in CI without any regression budget until someone added it to the baseline by hand (#1662).

## Decision

`bench.EvaluateStrict` marks every measured benchmark absent from the baseline as a failure and lists it in `Results` as unbaselined, while `Evaluate` keeps the permissive behavior for callers that intentionally allow unbaselined measurements. `game bench -strict` selects the strict evaluator and reports missing names as `[FAIL]` entries. The baseline YAML format is unchanged.

Two branches implemented this for #1662 and both merged; their notes, changelog fragments and tests are folded into this one record.

## Alternatives considered

### Append new benchmarks to the baseline during a check

A regression could become accepted without review.

### Make strict evaluation the default

Current partial baselines would fail immediately, and existing projects rely on exploratory benchmarks that are intentionally outside the tracked baseline. The opt-in flag lets the baseline expansion be staged.

## Consequences

CI can require new benchmarks to add an explicit baseline entry in the same change. Exploratory runs keep the warning-only behavior unless `-strict` is passed, and the repository's quality workflow stays permissive until its baseline covers the broader benchmark set.
