# Agent Note: Entity simulation LOD

Status: implemented

## Problem

Crowd systems ran every entity at full rate even when far from every viewer, and an entity standing on a distance boundary could oscillate between levels every step (#1727).

## Decision

`pkg/entities` exposes an `LOD` component shape, `LODBand` distance bands, `NearestViewerDistance` and the hysteresis-aware `ResolveLOD`. A level's boundary is the largest `MaxDistance` among its bands; leaving it requires crossing `boundary*(1+hysteresis)` and entering a nearer level requires coming within `boundary*(1-hysteresis)`. Band selection scans the slice without sorting or copying, so input order does not matter, equal distances resolve to the first band, and the call is allocation-free for per-entity use. The helpers leave scheduler ordering and component storage under the game's control.

## Alternatives considered

Implicitly applying LOD to every system was rejected because replication and broadphase systems must still see every entity. Sorting a copy of the bands on every call was rejected because it allocates per entity per step. A margin measured as a fraction of the band width (the issue's wording) was not used because the nearest band has no inner edge; a fraction of the boundary distance is defined for every band. Random level changes were rejected because replays require stable results.

## Consequences

Games opt systems into distance LOD incrementally and keep fixed-step replay behavior. The `LODSystem`, per-level caps, query exclusion filters and time slicing landed in [Entity LOD scheduling, caps and time slices](./2026-12-02-entities-lod-scheduling.md), and `LOD` can be registered as a snapshot codec there, so its cadence state survives a reload.
