# Agent Note: Loop leave pause policy

Status: implemented

## Problem

Games duplicated focus/background handlers for pausing and saving, with inconsistent behavior.

## Decision

Add `LeaveMode`, `Loop.PauseOnLeave` and `HandleLeave` to centralize leave callbacks and pause transitions.

## Alternatives considered

- Per-example lifecycle effects drift and omit inactive transitions.
- Auto-unpausing on foreground can resume gameplay unexpectedly.

## Consequences

Games can opt into one deterministic leave policy. Wiring to core lifecycle notifications and input reset remains follow-up work.
