# Agent Note: Project index and keyed YAML Git merge drivers, index rebuild, and editor conflict UI

Status: implemented

## Problem

Previously, only `*.scene.yaml` / `*.scene.yml` files had structural Git merging via `nsgo-scene` (see [git-scene-merge-driver-discovery](../bug-fix/2026-11-28-git-scene-merge-driver-discovery.md)). Every other canonical YAML format edited concurrently by teams—`game.index.yaml`, prefabs (`*.prefab.yaml`), screens (`*.screen.yaml`), state machines (`*.states.yaml`), cutscenes (`*.cutscene.yaml`), materials/resources (`*.material.yaml`, etc.), tilesets (`*.tileset.yaml`), data tables (`*.table.yaml`, `data/**/*.yaml`), localization string tables (`*.strings.yaml`, `locales/**/*.yaml`, `strings/**/*.yaml`), and `game.yaml`—fell back to Git's line-by-line text merge. Because canonical encoders sort keys and lists, independent additions near each other conflicted. Worst of all, a conflicted `game.index.yaml` no longer parsed, causing `refs.PlanIndex` to refuse to run ("refs: fix these first") and blocking `game index` from regenerating the file.

## Decision

Introduce two new Git merge drivers (`nsgo-index` and `nsgo-yaml`) beside `nsgo-scene`, add `game index -rebuild`, and extend the editor's Merge Conflict screen to open keyed YAML conflicts:

- **`nsgo-index` driver (`refs.ResolveIndexMerge` + `game merge -driver index`)**: unions `base`, `ours`, and `theirs` entries by `path` and never fails (exit 0). Single-side adds, edits, and deletes win cleanly; on same-path conflicts or duplicate UIDs across paths, it inspects the merged project tree via `os.OpenRoot` + `fs.ValidPath` (checking the file's top-level YAML `uid` or CRLF-normalized SHA-256) and keeps the entry matching the tree, falling back to `ours` when unavailable. Unparsable inputs are treated as empty indexes so a previously conflicted index never blocks Git.
- **`game index -rebuild` (`refs.IndexOptions.Rebuild`)**: separates `game.index.yaml` parse errors (`indexFileProblems`) from `game.yaml` problems (`indexProblems`) in `refs.Project` and records `indexFileRoots`. When `Rebuild: true`, `PlanIndex` ignores unparsable index files and rebuilds `game.index.yaml` from the project tree.
- **Generic keyed YAML merge engine (`internal/yamlmerge`)**: stdlib + `go.yaml.in/yaml/v3` only (no `nsgo` dependency, preserving headless purity for `pkg/datatable`). Format packages register their path patterns, optional content matchers, map-entry item paths, list identity keys (`ListKeySpec`), and optional `Canonicalize` (parse/validate/encode) hooks via `yamlmerge.Register` in `init()`:
  - `pkg/sceneformat` (`prefab`: `components` map or `type`-keyed list, `layers`, `objects`, `children`, `connections`)
  - `pkg/gameui` (`screen`: `nodes` and recursive `nodes.**.children` by `id`)
  - `pkg/animclip` (`states`: `parameters`, `states` by `name`; `transitions` by `(from, to, when)`)
  - `pkg/cutscene` (`cutscene`: `tracks` and `tracks.*.clips` by `id`)
  - `pkg/tilemap` (`tileset`: layers/terrains by `name`; `tiles` numerically sorted by `id`, with zero exported API changes to the Stable `pkg/tilemap` package)
  - `pkg/resource` (`resource`: `type`-typed shared resources) and `pkg/tooling/hotreload` (`shader_material`: `shader`-typed `*.material.yaml`)
  - `pkg/datatable` (`datatable`: `rows` by `id` with fallback keys `key`, `name`, `code`, `slug`)
  - `pkg/l10n` (`stringtable`: `strings` and `plurals` maps)
  - `pkg/project` (`project`: `game.yaml` autoloads, input actions/axes, audio buses/ducks, export presets, nav agents, packs)
- **Unified conflict report contract**: `sceneformat.ConflictDoc` (`version: 1`) accepts three additional scopes (`document`, `entry`, `item`) in `ValidateConflict` while remaining fully backward compatible with existing scene conflict reports. Both `nsgo-scene` and `nsgo-yaml` write `ConflictDoc` on real conflicts and exit 1.
- **Driver setup, check, and templates (`internal/scenemerge`, `internal/gamecli`)**: `game merge -setup` configures `merge.nsgo-scene`, `merge.nsgo-index`, and `merge.nsgo-yaml` and ensures `.gitattributes` routes all corresponding suffixes and directories (`data/**/*.yaml`, `locales/**/*.yaml`, `strings/**/*.yaml`, etc.). `game merge -check` and the editor banner flag any referenced driver missing from Git config. All template `.gitattributes` files and their embedded copies under `internal/gamecli/_templates/projects/` are synced to `scenemerge.GitAttributesContent`.
- **Editor Merge Conflict screen (`pkg/editor/merge_yaml.go`, `merge_git.go`, `merge_conflict.go`, `merge_conflict_ui.go`)**: `DetectSceneMergeConflicts` and `OpenMergeConflict` detect and open registered keyed YAML files via `OpenYAMLMergeConflictSession`. For keyed YAML sessions, the center panel renders clickable side-by-side **MINE** / **THEIRS** YAML views above a live assembled **RESULT** YAML pane, deterministic suggestions preserve non-conflicting fields from both sides (`yamlmerge.ResolveFields`), inline **Edit the result YAML by hand** validates through `yamlmerge.Resolve`, and `FinishMerge` validates with the format's canonical encoder and `game check` (skipping the 10-second scene playtest) before staging and completing the Git operation.

## Alternatives considered

1. **Put the keyed YAML merge engine in a new exported `pkg/` package**: would require adding a new package to `docs/{en,zh}/stability.md` and `skills/nsgo-game/references/packages.md` and freezing its internal AST/registry surface before external callers need it. Keeping it in `internal/yamlmerge` allows every format package in `github.com/nsgo-dev/game` to register cleanly while keeping the public API minimal.
2. **Define a separate conflict report YAML format for `nsgo-yaml`**: avoids touching `sceneformat.validConflictScope`, but forces tools, `isSceneConflictFile`, and docs to parse two nearly identical conflict schemas. Extending `sceneformat.ConflictDoc` with `document`, `entry`, and `item` scopes preserves a single `version: 1` contract.
3. **Have `nsgo-index` run a full `refs.Scan` during `git merge`**: guarantees every untracked or newly merged file is hashed immediately, but slows every Git merge and can misread partially materialized working trees under Git's `merge-ort`. Unioning the three indexes by path and consulting the tree only to break conflicts or duplicate UIDs is fast, deterministic, and leaves `game index` as a quick no-op or follow-up.

## Consequences

- **Benefits**: teams merging branches that add neighbouring assets, data table rows, string keys, screen nodes, or prefab components no longer hit avoidable line conflicts; a conflicted `game.index.yaml` never blocks `game index -rebuild`; the editor resolves prefab, screen, data table, and other keyed YAML conflicts with the same workflow as scenes.
- **Costs**: `internal/gamecli` and `pkg/editor` blank-import the registered format packages so `yamlmerge`'s `init()` registrations are active; `.gitattributes` in templates grows to list the keyed YAML suffixes and directories, and older clones that only configured `nsgo-scene` will be prompted once by `game merge -check` / the editor banner to re-run `go tool game merge -setup`.
- **Verification**: covered by `pkg/tooling/refs` (`TestResolveIndexMergeNeighboursAndTreeResolution`, `TestPlanIndexRebuildRecoversConflictedIndex`), `internal/yamlmerge`, `internal/scenemerge`, `internal/gamecli` (`TestMergeIndexAndKeyedYAMLEndToEndWithGit`, `TestIndexRebuildRecoversConflictedIndex`, `TestTemplatesMatchTemplateModules`, `TestReference`), `pkg/editor` (`TestKeyedYAMLMergeConflictPrefabScreenAndDataTable`, `TestPrefabMergeConflictMacOSScreenshots`), `internal/repocheck`, `staticcheck`, and `apidiffcheck`.
