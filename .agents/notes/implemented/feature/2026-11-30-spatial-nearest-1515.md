# Agent Note: Deterministic spatial nearest-neighbor queries

Status: implemented

## Problem

The [circle queries](2026-11-29-spatial-circle-1515.md) give games all possible targets in range. Selecting the nearest targets still needs another distance calculation and sort, and traversal order cannot settle ties consistently across the hash and quadtree.

## Decision

Both indexes measure squared distances to entry bounds and keep the closest `k` accepted results. They compare insertion sequence numbers when distances tie. The sequence survives a bounds update and changes when an entry is removed and reinserted.

The hash visits cell rings around the query point until the next ring cannot improve the results. It bounds the number of cell lookups by switching to the unvisited entries when the search approaches that cost or a clamped boundary. The quadtree examines the root items, which can include entries outside the world rectangle, then visits the closest child quadrants first and skips ones farther than the current candidate limit.

## Alternatives considered

- Sort all matching entries after a circle query. This reuses the existing query, but it needs storage for every match and cannot stop when closer candidates are already known.
- Use only ring traversal in the hash. This avoids scanning entries in dense worlds, but a large empty area can make traversal take much longer when the distance limit is large or unbounded.

## Consequences

Callers can reuse a result buffer. The indexes store an insertion sequence per entry and keep reusable candidate storage for the largest warmed `KNearest` query. Adopting the queries in Starburst and the RTS template remains separate work. Starburst already maintains a collision grid and needs a shared index to avoid a second per-frame rebuild. The generated RTS template uses a published dependency pin that predates these methods.
