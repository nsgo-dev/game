# Agent Note: game diff review summaries

Status: implemented

## Problem

A pull request that changes a scene is reviewed as canonical YAML text: a move between layers, a reparented child and a component edit arrive as unrelated hunks, and story-level edits such as a scene v2 instance's overrides are hard to see at all. The editor had object-level summaries, but only inside a running editor and only against `HEAD`; no command compared two commits, no tool could post the summary to a pull request, and Git's own diff could not use it.

## Decision

`game diff` compares two revisions, or the working tree against one revision, with the project's existing loaders and prints a stable object-level summary. It reads the old side from `git show` and the new side from another revision or the working tree, and lists Git's changed files including untracked ones when the new side is the working tree. The first argument is the range (`A..B`, `A`, or none for `HEAD` against the working tree); the rest are Git pathspecs.

- Scenes (`*.scene.yaml`, `*.scene.yml`) are parsed with `sceneformat`. `sceneformat.DiffObjectDetails` reports each object's added, removed or changed state by stable ID with its layer and parent on each side and its changed fields as YAML paths, so `overrides.body.x` and `components.health.max` are explicit; `sceneformat.DiffSceneFields` covers scene-level `inherits`, `overrides`, `layerOverrides`, camera, environment and so on. A parent is not reported merely because a child changed; the child carries its own entry.
- Prefab documents (`*.prefab.yaml`, `*.prefab.yml`) have no typed loader in this repository, so `sceneformat.DiffYAMLFields` compares their leaf values by path instead of inventing a prefab schema. Prefab scenes written by `game generate prefab` are `*.scene.yaml` files and go through the scene path.
- Canonical data tables (`version: 1` with `rows`) are parsed with `datatable.ParseDocument`; `datatable.DiffDocuments` matches rows by their `id`, `ID`, `key` or `name` column (suffixing repeated keys), so a changed non-key cell is one changed row while an identity change is a removal and an addition. Any other YAML file is compared field by field; other text and binary files are reported as changed.
- Renames are followed in two ways: Git's own rename detection, and the stable file uid in each revision's header or `game.index.yaml`. A deleted file and an added file with the same uid are paired as a rename even when Git's similarity detection misses it, which is the case the project index exists for.
- `-format text` is the default, `-format markdown` writes a pull request comment, and `-format yaml` writes a `version: 1` deterministic document for tools. Output contains no timestamps and is byte-for-byte stable for the same inputs.
- Exit codes are 0 when the comparison succeeded (changes included), 1 when a revision or file could not be compared or when `-check` found changes, and 2 on a usage error. Making changes a success by default keeps a "post the comment" CI step green; `-check` is the separate gate.
- `-old`, `-new` and `-path` compare two files directly with the same summary, for `git difftool` configured as `difftool.nsgo-scene.cmd`. `-patch` appends the plain unified diff after the summary.
- `.gitattributes` routes `*.scene.yaml`, `*.scene.yml`, `*.prefab.yaml`, `*.prefab.yml`, `*.table.yaml` and `*.table.yml` to `diff=nsgo-scene`, and `game merge -setup` configures `diff.nsgo-scene.command` as `sh -c 'go tool game diff -old "$1" -new "$4" -path "$0" -patch'`. Git runs an external diff as `sh -c '<command> "$@"' <command> <seven arguments>`, so the inner `sh -c` receives the seven arguments as `$0` (the path) through `$6` and passes only the flags to the CLI. `git diff` then prints the object-level summary above the text diff in every clone that ran the setup; `git log` and `git show` only run external diff drivers when asked, so `git log -p --ext-diff` prints the same summary, and the `git difftool` configuration remains available for a side-by-side viewer.
- The editor's Changes panel uses `sceneformat.DiffObjectDetails` and `DiffSceneFields` for scenes, `DiffYAMLFields` for prefab and other YAML documents, and `datatable.DiffDocuments` for canonical data tables, showing the changed rows and fields as badges above the text diff. Its **Compare with branch** menu reads the compared side from a selected local branch instead of `HEAD`, using the same functions.

The comparison lives in the format packages (`sceneformat.DiffObjectDetails`, `DiffSceneFields`, `DiffYAMLFields`, `datatable.DiffDocuments`), so the editor and other tools use it without importing the CLI. The editor's `compareSceneWithRevision` and `readChangeSides` only fetch bytes; all object, field and row descriptions come from those exported functions.

## Alternatives considered

- **Printing the raw text diff, or only line counts** was rejected because the issue exists precisely because canonical YAML hides moves, reparenting and component edits; the command adds structure that the text does not have.
- **Reading only `game.index.yaml` for renames** was rejected because an index is absent in a fresh project or an old commit and may be conflicted; each file's own `uid` header gives the same stable identity, and the index is consulted first when present.
- **Making a found change exit 1 by default** was rejected because the documented CI example posts the output as a comment and should not fail merely for having content; `-check` gives a gate for callers that want one, matching `game check`'s style rather than `git diff --exit-code`.
- **Adding a typed prefab document parser** was rejected as a new format; `*.prefab.yaml` has no loader and no schema in this repository, so the generic YAML field comparison is honest about what the file is.
- **Moving `DiffCutsceneChanges` into `pkg/cutscene` in this change** was rejected. Its `CutsceneChange` type carries the editor review session's state (`Reverted`), focus track and clip indices, and its grouping is tuned to the panel's revert semantics so reverting any group leaves a valid, non-overlapping cutscene. Moving it would either drag editor review state and display wording into the format package or introduce a second change type and keep the editor's one, which is duplication rather than sharing. `game diff` therefore treats `*.cutscene.yaml` as a plain YAML document for now, and the editor keeps this function until a cutscene diff belongs beside the cutscene format.

## Consequences

Reviewers get an object-level summary from a PR job, `git diff` and `git log -p`, or `git difftool`, and `game diff -format yaml` gives other tools a stable input. The new exported functions make the scene, prefab and data table comparisons shared by the editor and the CLI, so the two descriptions cannot drift.

Costs: `*.prefab.yaml` documents are compared by YAML path rather than by any typed notion of a prefab because none exists in this repository; a file whose bytes changed but whose parsed structure did not is reported with a "no object-level changes" note, since formatting-only edits are not the reason the command exists; and cutscenes are compared only inside the editor's review flow, not by `game diff`, until their comparison moves to the cutscene format package.

Related: [deterministic scene object diffs](2026-11-29-scene-diff-objects.md), which added `DiffObjects` and `DiffScenes`; this command extends that exported core and consumes it.
