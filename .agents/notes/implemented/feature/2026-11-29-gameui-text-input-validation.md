# Agent Note: Portable game UI text input validation

Status: implemented

## Problem

Native text fields need consistent max-length and printable-text filtering across desktop, mobile and IME bridges.

## Decision

`NormalizeTextInput` operates on runes, preserves Unicode composition text and optionally removes control characters and truncates to a maximum rune length. `KeyboardKind` documents the portable keyboard hint vocabulary without coupling gameui to a specific native input implementation.

## Alternatives considered

- **Truncate bytes**: corrupts UTF-8 and cuts CJK input.
- **Filter in each platform bridge**: allows desktop and mobile to diverge, so validation is centralized before native dispatch.

## Consequences

Games share deterministic text validation with `TextField`, `TextArea`, and the native input bridge documented in [game UI text fields and native input bridge](2026-12-01-gameui-text-field-native-input.md).

## Verification

`TestNormalizeTextInput` covers Unicode rune limits and control filtering. Gameui checks pass.
