# Agent Note: Cave Run AAB budget refresh for gameui containers and export presets

Status: implemented

## Problem

Main's Quality run on 04d9fb501 failed the Cave Run Android AAB budget: arm64-v8a native_libs measured 8,170,332 B compressed against a budget of 8,157,314 B (13,018 B over), while the archive (9,419,127 B) stayed under its limit. The last passing main run, on 287639396, measured 8,114,482 B, so native_libs grew by 55,850 B across 838bc2445 (named export presets and feature overrides), 182cca1d5 (gameui grid, flow, aspect-ratio, scroll and tab containers) and 04d9fb501 (gameui container hardening). Every pull request that runs the job inherits the failure.

## Decision

Refresh the total and per-ABI native_libs budgets from the measured main baseline with the repository's usual 5% headroom: 9,890,083 B total and 8,578,849 B native_libs.

## Alternatives considered

- Shrinking Cave Run's native libraries: the non-standard-library package set Cave Run links for android/arm64 is identical at 287639396 and 04d9fb501, so the growth is feature code in packages Cave Run already imports (gameui, project), not a tool-only package leaking into the runtime; there is nothing to cut without removing the features.
- Keeping the old limits: main and every pull request would keep failing the job.

## Consequences

Main's Quality workflow passes the Cave Run Android AAB budget again, and the next feature that grows native_libs by more than about 5% refreshes it the same way.

## Verification

Main's Quality job 143879688910 (run 46996840411) reported the measured sizes used above; this pull request's own Quality run re-measures them against the new limits.
