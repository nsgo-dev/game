# Agent Note: Cave Run WebAssembly size budget

Status: implemented

## Problem

The size workflow measured only a four-package probe, while the Cave Run web build was already produced by the examples workflow without a size limit. The probe budget note also described an older baseline, so its headroom did not reflect the current build. The checker’s gzip measurement is computed from the executable bytes, so it differs from the precompressed `.wasm.gz` file emitted by the web packager.

## Decision

Keep the probe gates and refresh all five checked-in CI budgets (`benchmarks/web-budget.json`, `benchmarks/caverun-web-budget.json`, `benchmarks/caverun-android-aab-budget.json`, `benchmarks/android-aab-budget.json`, and `benchmarks/ios-ipa-budget.json`) from fresh measurements with 5% headroom, replacing earlier estimates (such as Cave Run AAB's 15.3 MiB uncompressed estimate versus its actual 8.14 MiB archive). The Cave Run AAB budget was refreshed again on 2026-12-02 at 9,016,527 bytes for the archive and 7,767,724 bytes for compressed arm64-v8a native libraries after the sceneformat/editor field-drawers changes. Add separate quality workflow jobs for Cave Run's WebAssembly binary and Android AAB checked with `game size`.

Add `-baseline` to `game size` (backed by `sizecheck.LoadWasmBaseline`, `sizecheck.CompareWasm`, `sizecheck.LoadMobileReport`, and `sizecheck.CompareMobileReport`) so a report can render byte and percentage deltas against a prior `game size -json` output. On pull requests, each size budget job in `.github/workflows/quality.yml` measures `github.event.pull_request.base.sha` in a detached temporary `git worktree` (best-effort, so a base build error never blocks a fix PR) and passes the resulting JSON report via `-baseline` into `$GITHUB_STEP_SUMMARY`. Document all budgets, `-baseline`, and the Depot runners in English and Chinese.

## Alternatives considered

- Replace the probe gate with Cave Run only. The probe remains a fast signal for package-level changes, so removing it would lose a useful small build check.
- Measure the release ZIP as one archive. The existing WebAssembly checker reports raw and gzip sizes for the executable, which keeps the Cave Run gate comparable to the probe and avoids counting generated metadata twice.
- Compare against static baseline numbers stored in `benchmarks/*.json` instead of measuring the PR base commit. Static numbers avoid a second build in CI, but any intermediate commit that moves size without refreshing the budget file would appear in every later PR's delta rather than showing what the PR itself added.

## Consequences

- Benefits: CI enforces reviewed +5% budgets on both the probe and Cave Run across WebAssembly, Android AAB, and iOS IPA, and every PR job summary shows the exact byte and percentage delta introduced relative to its base commit. Developers can also compare local builds with `game size -baseline`.
- Costs: Pull request runs build each budgeted target twice (base worktree and head) on the warm Go build cache; push runs on `main` build once. A future change to assets or dependencies that exceeds the 5% headroom must update the budget through review after a fresh measurement.
