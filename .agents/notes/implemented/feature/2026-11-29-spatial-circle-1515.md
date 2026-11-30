# Agent Note: Deterministic spatial circle queries

Status: implemented

## Problem

`spatial.Hash` and `spatial.Quadtree` supported rectangular and point queries, but games still scanned every entry for radius-based targeting and pickup magnets. That duplicated broad-phase logic and made deterministic ordering easy to lose.

## Decision

Add `QueryCircle` to both indexes. Each method traverses the existing deterministic cells or quadrants, deduplicates hash entries with its generation counter, and tests the closest point on each bounds rectangle against the circle radius. The caller supplies a reusable output slice, and invalid circles leave it unchanged.

## Alternatives considered

A caller-side `Query` followed by a second filter would expose the cell-area approximation and duplicate the same bounds math. A nearest-neighbor heap would add an allocation-prone API before the package has a distance query contract, so this slice keeps the radius operation focused.

## Consequences

Targeting and pickup systems can avoid full scans while preserving deterministic result order. The [nearest-neighbor queries](2026-11-30-spatial-nearest-1515.md) cover the distance-ordered part of #1515 separately.
