# Agent Note: Save diagnostics

Status: implemented

## Problem

Templates received inconsistent raw or silent save-load failures, and future-version saves lacked a stable user-facing reason.

## Decision

Add `save.DiagnosticError` with stable codes, slot identity, message and recoverability. Future-version saves are explicitly non-recoverable.

## Alternatives considered

- Passing raw Go errors leaks implementation details and makes localization inconsistent.
- Silently disabling saves hides data-loss risk from players.

## Consequences

The [cards2d template](2026-11-25-template-cards2d.md) uses this API for a persistent newer-save notice and failed-write recovery, with localized guidance and copyable details. Damaged-save notices, startup recovery screens, and the remaining templates still need wiring.
