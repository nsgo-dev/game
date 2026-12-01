# Agent Note: Shared text effects contract

Status: implemented

## Problem

Text backends exposed different style fields, making outline, shadow, underline and strike-through impossible to describe consistently.

## Decision

`text.TextEffects` is embedded by bitmap, platform and SDF option values as a shared additive style contract. Rendering remains backend-specific until each path can implement its effects safely.

## Alternatives considered

- **Add fields independently to each backend**: causes divergent APIs and prevents shared game UI styles.
- **Implement all effects in one backend immediately**: risks coupling bitmap and native text rendering to unsupported platform primitives.

## Consequences

Callers can carry one effects value across text paths while existing rendering remains unchanged. Full backend rendering, rich markup tags, screen/theme fields, and `labelStyle` resources landed in [text-effects-and-label-style](../../implemented/feature/2026-12-01-text-effects-and-label-style.md).

## Verification

`TestTextEffectsRoundTripValues` verifies the shared value contract. Text package checks pass.
