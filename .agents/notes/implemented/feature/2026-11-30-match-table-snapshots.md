# Agent Note: Pinning multiple data tables for a match

Status: implemented

## Problem

A [single table view](2026-11-28-datatable-immutable-views.md) pins its rows and version together. Reading several independently reloaded views can combine incompatible rows, and a server match needs to keep the same balance data until it stops.

## Decision

`datatable.Set` loads registered files into one candidate with a single generation. It holds the writer lock from loading through validation and publishes the candidate with one atomic pointer store. Parse or validation errors preserve the previous snapshot and its version. Readers load one pointer and use typed, read-only rows without taking the writer lock or copying rows.

The candidate builds a primary-key index for each keyed table. References declared with `ref=<table>` are checked against those indexes before the optional application validator runs. A referenced table must be registered under that name and expose a key of the same Go type as the reference value or slice element. Readers use the same generation's index through `Lookup`.

`gameserver.Runner` pins the current snapshot before starting its initial matches, and a [match started at run time](2026-11-30-runtime-matches.md) pins the snapshot current when it starts. A caller can explicitly give a match an earlier snapshot, for example for replay. The snapshot version is available to result and replay callers on `Match.Data`.

## Alternatives considered

Pin a `Table.View` per file at match startup. This reuses the individual table API and works for independent data. A match can still pin incompatible generations when associated files reload separately.

Hold a lock across every read of the currently loaded group. This coordinates readers with writers but adds synchronization to repeated access and gives matches no retained view when a new generation replaces the group.

## Consequences

The group stays live as long as any match, replay, or other reader holds it. Concurrent writers serialize parsing and validation, so a slower reload cannot interleave with another publication. The caller treats rows and nested data as read-only. Keyed tables retain an index per generation and every reference is examined during reload. The room host and automatic epoch metadata are tracked in #1318 and #1700.

## Verification

Tests check parse and validation rollback, zero allocations for snapshot reads, consistency across concurrent reloads, and that a live match retains its rows while a later match gets a new version.
