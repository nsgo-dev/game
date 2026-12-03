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

The [cards2d template](2026-11-25-template-cards2d.md) uses this API for a persistent newer-save notice and failed-write recovery, with localized guidance and copyable details. The [rpg2d template](2026-12-03-rpg2d-save-notices-startup-screen.md) classifies every save and load failure into a localized notice, explains backup recoveries, and replaces its bare startup error with a screen that has the version, build, copyable details and Retry. The remaining templates still need wiring.
