# Agent Note: Optional entity query components

Status: implemented

## Problem

Systems needing an optional component had to perform a sparse `Get` inside every required-component callback.

## Decision

Add `Each2Opt[A, B, C]`, driving the smaller required store and passing a nil optional pointer when `C` is absent.

## Alternatives considered

- Collecting entities and resolving optional components later adds allocations and loses deterministic dense traversal.
- Making every component optional would weaken query semantics and complicate callback contracts.

## Consequences

Common optional-component systems avoid repeated lookups while preserving existing pointer lifetime and structural-change rules. `Each2Opt` is now generated in `pkg/entities/query_gen.go` alongside `Each1Opt`, `Each3Opt`, and exclusion-filtered variants; see [wide entity queries, optional filters, and typed world resources in snapshots](2026-12-02-entities-wide-queries-and-resources-1707.md).

## Verification

Focused test confirms nil and non-nil optional pointers for matching entities.
