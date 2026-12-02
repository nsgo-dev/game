# Agent Note: Scene groups budget refresh

Status: implemented

## Problem

The scene groups and tree lookups change increases the root module zip file count and the Cave Run Android AAB native library size beyond the existing CI budgets.

## Decision

Refresh the root module zip file-count budget to 7,500 files and refresh the Cave Run Android AAB total and native-library budgets from the measured branch baselines with 5% headroom.

## Alternatives considered

- Keeping the old limits would fail CI for the measured feature output.
- Raising limits without recording the measured baselines would make the budget change hard to review.

## Consequences

The feature branch can be checked against budgets that reflect its measured artifacts while retaining the repository's existing headroom policy.

## Verification

`go tool nsgo test ./internal/repocheck` and `bun run verify-notes` pass locally.
