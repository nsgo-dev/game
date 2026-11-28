# Agent Note: Wide entity query acceptance

Status: implemented

## Problem

Systems needing four components had to iterate a three-component query and perform a sparse `Get` for the fourth component, adding a branch and losing the query's intersection semantics.

## Decision

Add `Each4` as a generic sparse-set intersection query with deterministic dense-order traversal and callback pointers matching the existing `Each1` through `Each3` contract. World resources and optional queries remain separate follow-up APIs.

## Alternatives considered

Keeping the fourth lookup in user code preserves API size but repeats a hot-loop sparse lookup. Reflection-based arbitrary tuple queries would add allocations and weaken pointer validity guarantees.

## Consequences

Four-component systems can use the same zero-allocation style as narrower queries. The implementation currently drives the first component's store, so generated wider queries may later improve smallest-store selection consistently.

## Verification

Tests cover deterministic intersection order for four components, and `go tool nsgo test` plus `go tool nsgo check` pass for `pkg/entities`.
