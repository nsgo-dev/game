# Agent Note: core-free spatial index

Status: implemented

## Problem

The existing spatial indices take `nsgo/core` float32 geometry, forcing headless simulations to link the UI runtime and lose float64 precision.

## Decision

Add `pkg/spatial/index` with float64 `Point`, `Size`, and `Bounds`, and copy the deterministic Hash, Quadtree, and nearest-query algorithms into the package. Existing `pkg/spatial` remains unchanged for culling and compatibility.

## Consequences

Servers and replay verifiers can use the index without importing NSGo. Existing callers keep their current APIs; conversion is explicit at application boundaries.

## Alternatives considered

Changing the existing `pkg/spatial` types was rejected because it would break culling callers and force a broad API migration.
