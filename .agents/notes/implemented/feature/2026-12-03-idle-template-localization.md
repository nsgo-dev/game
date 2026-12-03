# Agent Note: Idle Template Localization

Status: implemented

## Problem

The idle template hard-coded player-facing HUD and overlay text, so a copied project had no example of choosing a language from the device locale or interpolating translated values.

## Decision

Embed strict versioned `l10n` YAML tables for English and Simplified Chinese. Select Chinese for `zh`, `zh-Hans`, any `zh-Hans-<region>` tag (Apple platforms report `zh-Hans-CN`), `zh-CN`, `zh-SG` and `zh-MY` device locales and use English as the fallback, including for Traditional Chinese. The notation button's accessibility label comes from the `hud.notation` key. Route the idle HUD and all overlays through the catalog with named parameters.

## Alternatives considered

- Keeping literals in Go was rejected because copied templates could not demonstrate locale selection or let authors translate the first screen without changing code.
- Reusing the visual novel's story catalog was rejected because the idle template has no story asset and needs a small standalone catalog for HUD and overlay messages.

## Consequences

The idle template now ships one additional locale and a small catalog initialization cost. The other templates remain unchanged and are still tracked by #1572.

## Verification

`go tool nsgo test ./template/idle/template` covers locale matching, table loading, and interpolation.

## Follow-ups

The remaining templates still need the same string-table migration under #1572.
