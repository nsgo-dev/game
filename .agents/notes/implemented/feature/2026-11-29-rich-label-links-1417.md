# Agent Note: Rich label link spans

Status: implemented

## Problem

Rich text markup had no link spans or game UI callback model, so codex and tutorial text could not activate destinations.

## Decision

Add `ParseRichLinks` for `[link=id]...[/link]` spans with plain-text rune offsets, and `gameui.RichLabel` for parsing and activating link IDs. Screen files declare it as a `rich_label` node: `textKey` supplies the markup, `fontSize`, `textColor` and `focusOrder` style and order it, and `ScreenBuildOptions.OnLink` binds a `func(linkID string)` under the node ID, validated like the other callback maps. The node is focusable only while its markup has a link, and focus activation reports the first link. It draws no background, so the format refuses `background`, `cornerRadius` and the outline, shadow, underline and strike effects on it rather than accepting fields it would ignore.

## Alternatives considered

- Treating links as special event names would lose source offsets needed for wrapped hit regions.
- Replacing the existing rich parser would risk regressions in color, icon and effect markup.
- One focus stop per link, so a gamepad reaches every link in a label. It is the complete answer for keyboard and gamepad players, but `Root` treats one widget as one focus stop, and per-link stops need either sub-widget focus in `Root` or one widget per span, both larger changes than this node needs. Labels with one link (codex entries, tutorial hints) are the common case; `RichLabel.Activate(index)` covers the rest from game code until that lands.

## Consequences

Widgets can expose link activation while the existing parser remains compatible. The `rich_label` screen node wires the first link to focus activation and the node callback. Per-link focus, per-span pointer hit regions and hover styling remain follow-up work, because platform text geometry is only available during drawing.

`ParseRichLinks` is now `ParseRich(src).Links` instead of a separate scanner, because the scanner's offsets drifted from `ParseRich`'s plain text; see `.agents/notes/implemented/bug-fix/2026-11-30-rich-link-offsets-one-parser.md`.
