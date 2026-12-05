# Agent Note: CI reruns a run whose only failures are lost runners

Status: implemented

## Problem

On 2026-11-30 at 17:45 UTC, `Test starburst (Windows)` on pull request 2685 and `Test dedicatedserver (Windows)` and `Test observatory (Windows)` on pull request 2672 failed after exactly 10m0s with no step logs, and `Examples Required CI` failed with them. The jobs API shows each job assigned to a Depot runner (`windows-2025`) with an empty `steps` list, and each check run carries one annotation: "The self-hosted runner lost communication with the server." The runner never ran a step: GitHub fails a job ten minutes after its runner stops reporting, whatever the job's `timeout-minutes` (25 for these jobs). Nothing in `examples.yml` or the examples ran, so no change there can prevent it.

Data from the jobs API: 1,740 Examples Windows jobs ran between 2026-11-30 06:49 and 22:46 UTC; 1,737 passed (median 2.8 minutes, p99 9.5, longest 11.6) and the 3 failures are the three above, started within 20 seconds of each other. A scan of the failed runs from 2026-11-24 found one more such job, `Test platformer2d template (Windows CRLF checkout)` in the Test workflow at 05:50 UTC on 2026-11-30. No job with steps failed in a way that pointed at a hang.

## Decision

- `.github/workflows/rerun-lost-runner-jobs.yml` runs on `workflow_run` completion of the pull request CI workflows (Check, Test, Examples, Quality, Changelog, Notes, Website, CodeQL). When the run failed and its attempt is below 3, it lists the attempt's failed jobs.
- A job is lost when it failed with no steps and carries an annotation saying its runner "lost communication with the server", which GitHub writes for self-hosted and GitHub-hosted runners alike. When the run has a lost job and every other failed job is a `Required CI` aggregator, it calls `rerun-failed-jobs`, which reruns the lost jobs and the aggregator that failed because of them. A run with any other failure is not rerun, so a failing test is never retried.
- Job timeouts stay as they are: the Windows lane's 25 minutes is more than twice its longest passing job, and the lost-runner failure does not involve it.
- Release is left out: rerunning a release run is a decision for whoever runs the release.

## Alternatives considered

- **Lower or raise `timeout-minutes`**: the lost jobs never reached their timeout; GitHub ended them at ten minutes on its own.
- **Retry inside the job (a retry step or action)**: no step of the job ran, so nothing inside it can retry.
- **Rerun every failed run once**: also retries real test failures and hides flaky tests, which the repository's CI policy forbids.
- **Rerun only the lost job through `POST /actions/jobs/{id}/rerun`**: a run with two lost jobs (2672) needs two reruns, and GitHub refuses a second rerun while the first is in progress; `rerun-failed-jobs` covers all of them, and the aggregator, at once.

## Consequences

- A pull request whose run fails only because a runner was lost turns green on its own, up to two reruns, without a push or a manual rerun.
- The workflow only takes effect from the default branch, so it acts on runs after it merges.
- A run with both a lost runner and a real failure stays red until the next push, which reruns everything anyway.
- The rerun shows as attempt 2 or 3 of the same run, so the lost attempt stays visible in the run's history.
