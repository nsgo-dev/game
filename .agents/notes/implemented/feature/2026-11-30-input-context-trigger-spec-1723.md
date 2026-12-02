# Agent Note: Input trigger descriptors

Status: implemented

## Problem

Input contexts and normalized vectors were available, but game configuration lacked a shared vocabulary for trigger adapters such as hold, tap, chord, and repeat.

## Decision

Add `TriggerSpec` and validation for the five trigger kinds and their duration/chord requirements. Keep event recognition in the caller's fixed-step adapter so platform input remains outside the descriptor package.

## Alternatives considered

- Embedding timing state in a serializable descriptor would make replay and per-player state ambiguous.
- Adding platform-specific gesture code to `Actions` would broaden the existing physical input boundary.

## Consequences

Configs can validate trigger intent consistently while existing context/vector behavior remains unchanged. Fixed-step evaluation of `TriggerSpec`, `Actions.Phase`, modifiers, `game.yaml` schema wiring, and per-context storage were subsequently implemented in [contexts, triggers and vectors in game.yaml](2026-12-01-input-contexts-triggers-vectors-game-yaml-1723.md).

## Verification

Focused validation tests cover valid hold/chord/repeat descriptors and reject repeat without an interval.
