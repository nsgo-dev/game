# Agent Note: World replicator configuration

Status: implemented

## Problem

Netplay had no shared contract for mapping replicated entity kinds to client prefabs or limiting server-side spawns.

## Decision

Add `ReplicatorConfig` with deterministic kind-to-prefab names and a validated spawn limit as the configuration boundary for future world bridges.

## Alternatives considered

- Hand-coded switch statements let server and client prefab tables drift silently.
- A zero-value unlimited limit can accidentally allow unbounded entity creation, so negative limits are refused.

## Consequences

Replicator implementations can validate mappings before spawning and report configuration errors. Entity codec synchronization and live server/client bridge behavior remain follow-up work.
