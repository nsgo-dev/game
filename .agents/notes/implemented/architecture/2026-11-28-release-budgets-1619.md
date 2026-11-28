# Agent Note: release size budget report contract

Status: implemented

## Problem

Project export budgets had no shared code-level report contract for release tooling and CI.

## Decision

Add `pkg/tooling/sizereport.Report` with package entries, total bytes, budget bytes and deterministic pass/fail validation. `OverBudget` returns a typed error message for release callers.

## Consequences

Release and CI integrations can share one report shape before platform-specific artifact measurement is wired. Web Brotli measurement and Go package attribution remain follow-up work.

## Alternatives considered

Keeping budget checks embedded in each command was rejected because editor, release and CI could diverge. A report containing only one total was rejected because package attribution is part of the requested release workflow.
