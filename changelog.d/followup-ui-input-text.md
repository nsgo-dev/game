### Fixed

- `game/pkg/gameui`: `Credits` with its `Valid` method and `CreditEntry.Author`, released in 0.4.0, is back after a merge replaced it with a duplicate `CreditsModel`, and gains `Sorted`; `PointerFilter.ShouldConsume` is false for `PointerPass`, matching `ResolvePointerFilter`; `Menu.NextEnabled` no longer panics on a step or index far below zero and skips the items `Selectable` refuses; `NormalizeTextInput` with `PrintableOnly` removes C1 control characters too; `AccessibleNode.RequiresName` no longer flags an unnamed group; `GridRects` never returns negative cell sizes; a `Custom` without an `Impl` is not focusable.
- `game/pkg/text`: `ParseRichLinks` ends a tag at the first `]` before a newline or another `[`, as `ParseRich` does, so a stray `[` before a link no longer hides it.

### Removed

- `game/pkg/a11y`: the unreleased `CaptionBridge`, a duplicate of `CaptionEmitter` and `cutscene.CaptionBridge` (#1774).
