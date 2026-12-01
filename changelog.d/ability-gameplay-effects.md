### Added

- `stats`: version 2 gameplay effects with `instant`, `timed`, and `infinite` kinds, fixed-step `period` with `tickOnApply`, stacking policies (`limit`, `by: target|source`, `onReapply: refresh|extend|keep|separate`, `period: keep|reset`, `onExpire: all|one`), `tags`, `grantTags`, `require`/`ongoing`/`immuneTo` tag queries, `chance` drawn from `random.Stream`, effect lifecycle events (`OnEffect`), named Go hooks (`SetEffectHook`), `cues.Player` event conversion (`EffectEvent.CueEvents`, `Sheet.ActiveCues`), `tags.Container` mirroring, and full `Snapshot`/`Restore` support (#1721).
- `ability`: version 2 ability sets replacing string `conditions` with `requires`, `blockedBy`, and `cancels` gameplay tag queries, ability `tags`, declared `effects` (`to: self|target`), `Caster.TryActivateOn`, `ReasonBlocked`, and `Caster.Sheet`/`Tags`/`Effects`/`Source` wiring (#1721).
- `tooling/assetcheck`, `tooling/refs`: validate and rename gameplay tags across version 2 `stats` effect queries and version 2 `ability` sets (#1721).

### Changed

- `stats`: `Sheet.Apply` and `Sheet.Refresh` now return `(EffectHandle, error)` instead of `([]ID, error)`, `Effect.Kind` is now typed `EffectKind`, `Effect.ImmuneTo` is now `*tags.QueryDoc` (version 1 flat tag lists continue to load and round-trip losslessly), and `CurrentVersion` is now `2` (`MinVersion` is `1`) (#1721).
- `ability`: `CurrentVersion` is now `2` (`MinVersion` is `1`); version 1 sets with `conditions` continue to load and round-trip losslessly (#1721).
