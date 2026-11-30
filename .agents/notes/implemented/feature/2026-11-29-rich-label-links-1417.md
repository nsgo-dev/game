# Agent Note: Rich label link spans

Status: implemented

## Problem

Rich text markup had no link spans or game UI callback model, so codex and tutorial text could not activate destinations.

## Decision

Add `ParseRichLinks` for `[link=id]...[/link]` spans with plain-text rune offsets, and `gameui.RichLabel` for parsing and activating link IDs.

## Alternatives considered

- Treating links as special event names would lose source offsets needed for wrapped hit regions.
- Replacing the existing rich parser would risk regressions in color, icon and effect markup.

## Consequences

Widgets can expose link activation while the existing parser remains compatible. Wrapped line-box hit testing, hover/focus integration and screen-node schema remain follow-up work.

`ParseRichLinks` is now `ParseRich(src).Links` instead of a separate scanner, because the scanner's offsets drifted from `ParseRich`'s plain text; see `.agents/notes/implemented/bug-fix/2026-11-30-rich-link-offsets-one-parser.md`.
