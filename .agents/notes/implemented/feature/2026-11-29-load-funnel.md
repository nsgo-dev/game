# Agent Note: Load funnel core

Status: implemented

## Problem

Web startup stages had no shared Go-side record of when download, compile, and first playable milestones completed.

## Decision

`liveops.LoadFunnel` records each named stage once, computes durations from an injectable clock, and emits one consent-gated `load` analytics event on `Finish`.

## Alternatives considered

Sending every mark would inflate analytics and make retries duplicate sessions. Reading the wall clock directly in tests would make stage ordering and durations nondeterministic.

## Consequences

Hosts can forward loader marks into a stable event without sending data before consent. Loader bridge wiring and batched delivery remain follow-up work.

The [development startup recorder](2026-11-30-game-startup-timing.md) exposes local loop and playable milestones in the debug overlay and MCP.
