# Agent Note: Input glyph-set format

Status: implemented

## Problem

Button prompts had fixed built-in labels and icon keys, but no reviewable format for platform-specific glyph metadata.

## Decision

`GlyphSet` defines strict version-1 YAML mapping device families and input tokens to `Prompt` labels, glyphs, and icons. Unknown fields, missing version, trailing documents, and empty entries are refused. Errors are `*loaderr.Error` values with the field path and line, as the other YAML formats report them, and the format runs `formattest.Run` with an `input#glyphs` entry on the File Formats page, so its example and fixture must round-trip byte for byte. Runtime `PromptTable` remains the override and fallback mechanism, with `SetGlyphSet` and binding-aware `PromptFor` resolving current action bindings before fallback prompts.

The table stores its built-in prompts separately from explicit `Set` and `SetMany` entries. The explicit entries still take priority. Current bindings and glyphs come next, followed by the built-in prompts. Table-only lookup keeps the same device fallback order.

## Alternatives considered

Keeping every glyph in Go requires code changes for art metadata. Permissive maps allow misspelled keys to silently produce blank prompts.

Treating built-in prompts as explicit entries made them easy to initialize, but a prefilled action such as `jump` never showed a rebound key's glyph.

## Consequences

Projects can version and review prompt glyph metadata independently from code. [Screen prompt nodes](2026-11-30-screen-input-prompts.md) consume the same lookup. The placeholder pack has yet to ship glyph art.
