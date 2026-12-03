# Agent Note: Versioned credits YAML resources

Status: implemented

## Problem

The gameui credits model had no on-disk representation, so a game's team and asset acknowledgements could not be loaded by a running game or reviewed as a stable resource.

## Decision

`gameui.CreditsFile` defines version 1 of `credits.yaml` with title, app version, optional build and team metadata, and asset entries. It is an authored format: a person writes and edits it beside the game's assets, even when a tool drafts the first entries. So it follows the repository's authored-format rules in full: `formattest.Run` checks it under the Doc `gameui#credits`, docs/en/formats.md and docs/zh/formats.md carry its entry and example, and `tools/gameschema` publishes `https://nsgo.games/schemas/credits.v1.json`, which `MarshalCreditsFile` names in a `yaml-language-server` comment on the first line.

The parser uses YAML known-field checking, rejects trailing documents, missing or unsupported versions, a missing title or appVersion, and team members or entries without a name, all as `*loaderr.Error` values with a field and a fix. The encoder writes 2-space YAML, like the screen format in the same package, and keeps team and entry order exactly as written, so loading and saving a file changes nothing. Display order is the reader's choice: `Credits.Sorted` returns the entries by name.

## Alternatives considered

Sorting entries by name when saving made the output independent of input order, but a hand-written file with unsorted entries would be rewritten by a load and save, which breaks the lossless round-trip rule. Refusing unsorted entries would keep the round trip but make adding an entry at the end of the list an error for no runtime benefit, since `Credits.Sorted` already orders entries for display.

Listing the format in `programWrittenDocs` instead of publishing a schema was rejected because nothing in the repository generates `credits.yaml`; people write it.

A JSON resource would provide strict decoding but would diverge from the repository's authored YAML formats.

## Consequences

Games can ship and load a reviewable credits resource with editor validation and completion. The format is versioned, so future fields require an explicit version bump and schema. A tool that generates the file should write entries in the order it wants them kept. Rendering and template wiring remain separate follow-up work for issue #1571.
