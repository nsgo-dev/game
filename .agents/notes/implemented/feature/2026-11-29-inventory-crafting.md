# Agent Note: Atomic inventory crafting

Status: implemented

## Problem

Crafting systems need to exchange multiple input stacks for outputs without losing inputs when outputs cannot fit.

## Decision

`inventory.Recipe` and `inventory.Craft` clone a container, remove validated inputs, add outputs, and commit the slot state only when every operation succeeds.

## Alternatives considered

Removing inputs before checking output capacity can destroy player items on a full bag. A separate transaction type would add state and API surface without improving this small exchange contract.

## Consequences

Games can use `inventory.Recipe` and `inventory.Craft` for lightweight single-container atomic crafts. Full YAML recipe books, multi-container exchanges, per-stack data and timed/offline crafting queues are implemented in [2026-12-01-inventory-crafting-recipes-and-stack-data-1520.md](2026-12-01-inventory-crafting-recipes-and-stack-data-1520.md).
