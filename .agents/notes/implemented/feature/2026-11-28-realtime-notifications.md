# Agent Note: Persist and fan out realtime notifications

Status: implemented

## Problem

Online services had no common notification inbox or in-process delivery primitive for a future authenticated realtime socket (#1686).

## Decision

`realtime.Store` originally provided an in-memory notification primitive; it has since been expanded into the full authenticated WebSocket service, SQL `Store` implementations, cross-process `Bus`, and native/web client described in [realtime socket envelope and inbox](2026-12-02-realtime-socket-envelope-and-inbox.md).

## Alternatives considered

- Poll each service independently: rejected because it duplicates storage queries and delays delivery.
- Persist every event: rejected because typing/status-style events should be transient.

## Consequences

Server code can deliver offline persistent notifications and online ephemeral events through one contract. Socket and database implementations can build on this transport-neutral core.
