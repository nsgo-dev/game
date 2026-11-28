# Agent Note: Cave Run package size budgets

Status: implemented

## Problem

The quality gate measured only a small size probe while the real Cave Run outputs had no reviewed budgets.

## Decision

Add checked-in JSON budget baselines for Cave Run web and Android arm64 artifacts and document the Depot-runner quality gate.

## Alternatives considered

- Keeping only a probe budget misses application-level dependencies and asset growth.
- Hard-coding limits in workflow YAML makes review and historical updates difficult.

## Consequences

CI integration can enforce real-game package budgets from versioned files. Workflow wiring and fresh artifact measurement remain follow-up work.
