# Agent Note: Rich link offsets come from ParseRich

Status: implemented

## Problem

`ParseRichLinks` (`pkg/text/rich_links.go`) was a second scanner beside `ParseRich`. `ParseRich` did not know `[link=id]` and kept the tags as literal text, so its `PlainText` was longer than the text `ParseRichLinks` counted offsets in. The scanner also disagreed with `ParseRich` on markup `ParseRich` keeps literal: a closing tag that does not match the innermost open tag, an unclosed tag, and tags beyond `maxRichTagDepth`. `gameui.RichLabel` takes its spans from `ParseRichLinks`, so any of these shifted a link onto the wrong glyphs (#1417).

## Decision

`ParseRich` parses `[link=id]...[/link]` as a tag of its own (`richTagLink`) that adds no text and no style. The emitter counts glyph tokens while it flattens the parse tree and records each closed link as a `RichLink` in the new `RichText.Links`, with rune offsets into `PlainText`. `ParseRichLinks(src)` is `ParseRich(src).Links`, so there is one parser and the two can no longer disagree.

Links follow the same forgiving rules as every other tag: an unclosed or mismatched link is literal text and reports no span. A link that contains another link drops both spans and keeps their text, as the old scanner did.

## Alternatives considered

- Keep the scanner and teach it the stack rules of `ParseRich`. It keeps `ParseRich` untouched, but it means two implementations of the same grammar that must change together, which is how they drifted apart.
- Carry the link ID on `RichStyle` instead of a span list. Layout and drawing would see it per glyph, but `richStylesEqual` and every style comparison would have to learn it, and callers that want spans would rebuild them.

## Consequences

`RichText` has a `Links` field; existing callers that build `RichText` by hand are unaffected. `ParseRichLinks` now reports no span for markup `ParseRich` renders as literal text, where it used to strip tags `ParseRich` kept. Hit testing over wrapped lines still has to map these rune offsets to layout placements; that part of #1417 is open. The earlier decision is `.agents/notes/implemented/feature/2026-11-29-rich-label-links-1417.md`.
