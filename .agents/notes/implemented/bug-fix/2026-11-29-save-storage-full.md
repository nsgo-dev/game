# Agent Note: Save storage-full error boundary

Status: implemented

## Problem

Storage-backed saves exposed platform-specific full-disk errors, so games could not show one recovery message across backends.

## Decision

`save.ErrStorageFull` wraps `core.StorageFullError` and operating-system disk-full errors while preserving the underlying error for callers that need details. The same sentinel applies when writing a [damaged copy](../feature/2026-11-30-save-recovery-quarantine.md).

## Alternatives considered

- Match operating-system error strings in each game. Those strings differ across platforms and backends, so the package exports one sentinel.

## Consequences

Games can detect storage exhaustion consistently with `errors.Is`, while backend-specific diagnostics remain available through the wrapped error.
