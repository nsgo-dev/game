# Agent Note: Deterministic game-time clock

Status: implemented

## Problem

Games independently count in-game minutes and roll seasons, making schedules and save/replay behavior inconsistent.

## Decision

`pkg/gametime.Clock` advances from explicit fixed durations, exposes a value date, rolls configured season lengths, and supports skipping to a sleep hour. Time shorter than an in-game minute is kept in the exported `Partial` field, as a fraction `Partial/DayLength` of a minute computed with 128-bit arithmetic, so per-frame steps add up exactly to one step of their total length and a saved clock keeps the remainder. The first version truncated each step to whole minutes, so a clock stepped every frame with a day length of minutes never moved. An unexported remainder was rejected because a saved and restored clock would then drift from one that was never saved.

## Alternatives considered

Using wall-clock timestamps would make simulation and replay depend on device time. Coupling the clock to `game.Loop` would prevent deterministic unit use and sleep skips.

## Consequences

Schedules and lighting systems can consume one shared deterministic date. Versioned YAML calendars, timed events, daily schedules, snapshots, day-night gradients, and `flow.Vars` bindings are documented in [Game time calendars, schedules, timed events, and day-night lighting](./2026-12-02-gametime-calendar-schedules-daynight.md).
