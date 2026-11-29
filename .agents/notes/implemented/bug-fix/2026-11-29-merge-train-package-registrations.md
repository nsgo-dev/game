# Agent Note: register the packages the merge/2387 train added, and undo its stale overwrites

Status: implemented

## Problem

The merge/2387 integration merged about 640 commits without running CI, and `internal/repocheck` failed in eleven tests. Three kinds of damage caused it. Branches cut before the layout change recreated packages at moved paths: `pkg/debug` and `pkg/effects` came back beside `pkg/tooling/gamedebug` and `pkg/postfx`, and `pkg/perf/session` used the `perf` name the layout rejects. Two branches written for the same issue landed as two packages (`online/compliance` and `online/antiaddiction` for #1649, `pkg/debug` and `gamedebug` for #1433, #1434 and #1438). Conflict resolutions took the older branch side over newer main: the merges of `pkg/battle`, `pkg/motion` and `pkg/online/eos` replaced the documented, fixed versions with the first drafts and dropped the Steam sections of the achievements, leaderboard and presence guides, and later merges dropped the LAN, realtime and entity layout paragraphs and the anti-addiction section of the accounts guide. On top of that, about twenty new packages arrived without doc comments, catalog, stability, skill or shipping-china rows, format entries or conformance tests.

## Decision

- Delete `pkg/debug` and `pkg/effects`: `gamedebug` already holds the monitors, movie capture and pprof helpers in their fuller form, and `postfx.Over` is what #1701 asked for. Their fragments and notes go with them.
- Rename `pkg/perf/session` to `pkg/sessionstats` and its guide to `sessionstats.md`, following the naming rules in `2026-11-27-repository-layout-2.md`.
- Keep `online/antiaddiction`, the name #1649 proposes, and fold `compliance`'s behavior into it: a missing time zone database and a negative age or amount fail closed, and `Window` returns the start of the window, not the next midnight, before it opens on an allowed day.
- Restore `pkg/battle`, `pkg/motion` and `pkg/online/eos`, and the guides the same merges touched, to the main side of those merges (`5ac7466b9^1`, `56bb46c0f^1`, `84ed4e2c3^1`). No later commit touched those files. `pkg/rpgdata`, overwritten the same way by `195b9bfd0`, is left as main has it because #2445 is rebuilding it.
- Give the YAML formats that lacked them (`anim3d#bonemap`, `editor/agentdir`, `online/netplay#layout`, `tooling/dlc`, `tooling/genjob`) an entry on both File Formats pages, a canonical testdata file and `formattest.Run`. Their loaders now return `*loaderr.Error` values with the field and line. `EncodeLayoutYAML` now writes two-space indentation, as the repository's other encoders do.

## Alternatives considered

- Listing the new packages in the exemption maps (`notFormats`, `onlineHelperSubpackages`, `stdNameExemptions`). Rejected: those maps are for packages that really have no format or no row of their own, and exempting real formats would hide the gaps the tests exist to find.
- Reverting the merges wholesale. Rejected: most of what they brought is wanted; only the stale overwrites and the duplicates are wrong.
- Keeping `compliance` as an alias of `antiaddiction`. Rejected: neither package has been released, so there are no importers to protect.

## Consequences

`go tool nsgo test ./internal/repocheck` passes once #2444 (sceneformat motion behaviors) and #2448 (OIDC verifier) land, since they restore the code that the remaining doc comment and format version checks look for. A package added later still has to bring its doc comments and catalog rows, and conformance tests if it reads a format, in the same pull request; the repocheck tests are what catch it, so integration merges must run them before they push.
