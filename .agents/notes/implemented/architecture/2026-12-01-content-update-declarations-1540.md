# Agent Note: Content update declarations in the catalog and quest book

Status: implemented

## Problem

A live game renames and retires items, quests and objectives between releases. Saves written before the change name the old IDs, and every gameplay package that restores progress refused such a save and left the whole restore undone: an inventory slot holding a removed item failed with `ErrUnknownItem`, a stack above a lowered `maxStack` with `ErrInvalidCount`, and a quest log naming a removed quest or objective with `ErrInvalidSnapshot`. The fix a game author had was a save schema bump and a hand-written `save.Migration` that knew where each package keeps its IDs inside the game's own save struct, for a change the content files already describe.

An earlier slice added `inventory.Container.RestoreMigrated` with explicit rename and retirement maps ([inventory content ID migration](2026-11-29-inventory-content-migration-1540.md)), but nothing in the authored files declared the change, quests had no equivalent, and the `save.Game` parts kept restoring strictly.

## Decision

The item catalog and the quest book gain a version 2 format with `renamed` and `retired` sections, and the packages restore through them by default when the game asks for it.

- `inventory.CurrentVersion` and `quest.FormatVersion` are 2, with a new `MinVersion` of 1. Version 1 files stay valid and are written back as version 1 byte for byte; version 2 files add the two sections. `Parse` refuses `renamed` or `retired` in a version 1 file.
- An item catalog's `renamed` maps an old item ID to a current one and its `retired` entries carry an optional `replacement` and an optional `refund` grant. Every old ID must resolve, through any chain of renames and replacements, to an item the catalog defines; retired entries without a replacement drop their stacks. `Catalog.Renamed` exposes the resolved map and `Catalog.Retired` the declared entries, so a game can read the refund.
- The quest book's `renamed` holds `quests` (old ID to current ID) and `objectives` (old ID, new ID, and the current quest ID that scopes them); `retired` holds quest IDs and objective entries with an optional `replacement`. Objective rules name the quest by its current ID: a snapshot's quest ID is mapped first, then its objective progress is resolved inside the resulting quest.
- `Container.RestoreContent`, `Equipment.RestoreContent` and `Log.RestoreContent` apply those declarations and return a `RestoreReport` of every change: which saved ID became which current one, which stack or progress was dropped, and, for quests, how much saved progress was clamped by a lowered count. Quest progress above a lowered `count` clamps; when clamping completes every required objective of an active quest, the quest becomes `Completed` so the game can grant its rewards from the report.
- `Container.SavePartContent`, `Equipment.SavePartContent` and `Log.SavePartContent` apply the declarations inside a `save.Game` part and pass each report to a callback, so games that restore through parts are covered too.
- `Restore`, `SavePart` and `RestoreMigrated` keep their behavior: strict restores still refuse the save, and explicit maps still work for policies stored outside the catalog. The catalog is the default place for the declaration, not the only one.

## Alternatives considered

### Make `Restore` silently accept or drop unknown IDs

Silently dropping unknown content hides an undeclared content change: a typo in an item ID would erase a player's item instead of failing the load. Keeping `Restore` strict and putting leniency behind an explicit call means the game opts into a policy and still gets the old refusal where it wants it.

### Require the game to supply the maps, as the earlier slice did

The earlier slice made the game build rename and retirement maps from its own release metadata and pass them to `RestoreMigrated`. It works, but the content files are exactly where the change happens, the maps had to be kept in sync with `items.yaml` by hand, and the `save.Game` parts could not use them without abandoning the parts. Declaring the change once in the file the designer already edits is the one-line cost the issue asked for.

### Bump the save schema for every content change

A `save.Migration` transforms the game's save struct from one version to the next. Content renames do not change the save's shape, only the IDs inside values the packages own, so a migration would duplicate knowledge of each package's snapshot layout and force a version bump per item or quest. Save migrations remain for structural changes, such as a renamed field or a new prerequisite the declarations cannot express.

### Make every restore lenient

Making the packages lenient by default would break games that rely on a strict refusal to catch a corrupted save, and it would hide a save that names content no declaration covers. `RestoreContent` is the opt-in, and undeclared IDs still fail, which is what makes a missing declaration visible.

## Consequences

Games can declare a rename or retirement where the content lives and keep old saves loadable without a save schema bump, and they receive the changes as data for refunds, notices and analytics. The strict methods remain for games that want the old behavior, and version 1 catalogs and quest books keep working unchanged, so upgrading does not force a content file rewrite.

The cost is two more format versions and about twice the restore code paths: a strict `prepareRestore` and a content-aware `prepareRestore`, which must agree on every invariant they share else a save would behave differently through the two. An undeclared removal still fails at load, and reviews must catch it; `game check` does not yet compare a catalog or book against the last release tag, because a project declares no content file paths and the check has no Git access.

Two behaviors are worth knowing. Quest progress in an ordered quest whose earlier required objective was retired without a replacement is still refused rather than reordered, and a new prerequisite that never started is still refused; both need a `save.Migration`. A `retired` item with a `replacement` is treated as a rename in the report, so the game tells refunds apart by looking the old ID up in `Catalog.Retired`.

## Testing

`pkg/inventory` and `pkg/quest` cover a renamed item, a retired item with a replacement, a retired item dropped with a refund, a lowered `maxStack` splitting a stack into free slots, a renamed quest and objective, a retired quest and objective, a clamped quest count that completes an active quest, the strict refusals of the same snapshots, the save parts applying the declarations on load, and the invalid declarations the loaders refuse. Both packages keep their `formattest` conformance checks on a version 1 and a version 2 fixture, and the tests run through `go tool nsgo check` and `go tool nsgo test` on the remote build machine.
