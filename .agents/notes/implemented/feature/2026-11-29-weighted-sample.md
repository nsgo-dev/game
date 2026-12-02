# Agent Note: Weighted sampling without replacement

Status: implemented

## Problem

Loot offers need several distinct weighted choices, while repeated independent weighted rolls can return duplicates. `loot.Roller` draws each pick independently, so games building distinct upgrade or shop offers had to duplicate stream and weight handling.

## Decision

`random.Stream.SampleWeighted(weights, k)` repeatedly calls `Stream.WeightedIndex` on a copy of the weights, zeroes each selected entry and returns up to `k` distinct indexes in draw order. It skips zero-weight entries, consumes one draw per returned index, and panics on a negative, NaN or infinite weight even when `k` is 0, like `WeightedIndex`.

Two branches for #1517 landed at once: this method and a package-level `random.SampleWeighted(s, weights, k, dst)` with the same algorithm. The package function was removed before any caller used it, so the module has one API; the method matches `WeightedIndex` and validates its input the same way.

## Alternatives considered

### Shuffle candidates uniformly

Shuffling all options ignores weights and would require callers to implement a second weighted path.

### Retry duplicates in the caller

A caller-side duplicate retry loop biases outcomes and can fail when few options remain.

### Add offer state to `loot.Roller` immediately

A full pool and stock model needs format and save-state decisions beyond this reusable primitive. Keeping sampling in `random` lets loot, progression and shop systems compose it without changing existing table formats.

## Consequences

Loot drafter implementations can request distinct offers from one seeded stream while staying replayable. Pool YAML, prerequisites, rank gating, finite copies, rerolls, banish, lock and save state are implemented on top of this helper in [loot draft pools](2026-12-02-loot-draft-pools.md).
