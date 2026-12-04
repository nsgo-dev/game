# Agent Note: Bounded netplay lag compensation

Status: implemented

## Problem

Server-authoritative action games need to test attacks against the recent world state a client rendered. Replication already exposes ticks and interpolation, but no reusable server-side history or rewind query existed.

## Decision

`pkg/online/netplay/lagcomp` provides `LagCompensator`, which records sorted 2D and 3D hit volumes in a bounded tick ring. Queries clamp requested ticks to retained history and an optional per-peer rewind limit, report the effective tick and interpolation fraction, exclude the acting entity, and return deterministic entity-ordered hits. Shapes are tested through the physics packages so callers can use their existing collision geometry without creating a temporary world.

The history is explicitly application-owned. A server records hit volumes after its authoritative step and supplies the tick and interpolation fraction carried by an action input. The compensator does not infer client timing from RTT or rewind the shooter automatically beyond the explicit exclusion argument.

## Alternatives considered

A server-wide physics-world rewind was considered, but it would couple netplay to one simulation ownership model and make rollback of user-defined colliders impossible. Keeping only `EntityState` transforms was considered, but it cannot represent 2D polygons or 3D compound shapes. Both alternatives were rejected in favor of caller-supplied physics shapes.

## Consequences

The API works for native and WebAssembly targets and keeps rewind policy bounded and observable. Shape interpolation translates matching shapes by their bounds center, while changes in shape kind use the newer shape. Compound and chain translations may allocate inside the physics package, so applications that require strict zero-allocation hot paths should use primitive shapes or preallocate their own query layer. The ring does not modify `ServerWorld` automatically, which keeps existing replication behavior unchanged.
