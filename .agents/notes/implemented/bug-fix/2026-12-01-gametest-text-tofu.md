# Agent Note: Mark unsupported bitmap glyphs in RenderOps

Status: implemented

## Problem

The deterministic bitmap text fallback substituted a blank glyph for every rune outside its small table. Localized labels in CJK, accented, or Cyrillic scripts therefore disappeared from review images without indicating unsupported coverage.

## Decision

Use a visible 5×7 tofu outline for unsupported runes while retaining the existing glyph table and advance width.

## Alternatives considered

- Add a complete Unicode bitmap font: rejected because it would add a large binary asset and make deterministic test output depend on a new font dataset.

## Consequences

Golden images expose unsupported text and preserve one fixed cell per rune. Existing supported glyphs and their metrics remain unchanged.
