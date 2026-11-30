### Fixed

- `game/text`: `ParseRich` understands `[link=id]...[/link]`, leaving the tags out of `PlainText` and recording the spans in the new `RichText.Links`, and `ParseRichLinks` returns those same spans, so link offsets always match the plain text and `gameui.RichLabel` no longer activates the wrong span when links are mixed with other tags (#1417).
