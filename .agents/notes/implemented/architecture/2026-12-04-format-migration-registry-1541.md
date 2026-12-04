# Agent Note: Project format migration registry

Status: implemented

## Problem

An engine upgrade can raise the version of a format a project's files are written in. Before this change `game migrate` upgraded only a version 1 `game.yaml`, so scenes (versions 1 to 4) and cutscenes (versions 1 and 2) stayed at mixed versions forever, the oldest version could never be retired, and each format change needed a hand-written script per project (#1541).

## Decision

`pkg/tooling/migrate` holds a `Registry` of `Format` values. A format names itself, matches files by their slash path, states its `Current` version, lists `Step`s from one version to the next, and gives a `Canonical` function that parses with the format's own parser and encodes again. `Register` refuses a format whose steps do not form one chain of increasing versions ending at `Current`, so a format package that raises its version without a step fails `TestBuiltinReachesCurrentVersions`.

A step is a function on the decoded YAML document (`File.Root`, a `*yaml.Node` mapping); a nil `Apply` means the version only added optional fields. The registry sets the `version` field to the step's `To` after each step, encodes the node, and runs `Canonical`, so a migrated file is in the form an editor save writes and any mistake a step makes is caught by the real parser before anything is written.

`Registry.Migrate` leaves a file at or above its target untouched, comments and layout included, which makes a second run change nothing and keeps `game project fmt` the owner of formatting current files. A file newer than `Current`, older than the first step, or that the format's parser refuses, before or after upgrading, is an error; a current file is parsed but not rewritten. `Registry.Plan` walks an `fs.FS` with `game index`'s directory rules, collects every failure, and returns them joined; `game migrate` writes nothing unless the whole plan succeeds.

`Builtin` registers `project` (`game.yaml`, with the version 1 to 2 step that used to live in `internal/gamecli/migrate.go`), `scene` (`*.scene.yaml`/`.yml`, steps 1 to 4 that only change the version) and `cutscene` (`*.cutscene.yaml`/`.yml`, step 1 to 2). The project step resolves plugin modules through a `ResolvePlugin` callback, so the registry stays free of `go list` and the CLI keeps its module lookup.

`game migrate [dir | file]` drives it: `-check` lists files behind their target and exits 1, `-dry-run` prints what the real run writes, and `-to format=version` (repeatable) pins a target that must be the format's first version or the end of one of its steps.

## Where steps live

Steps sit in `pkg/tooling/migrate`, not in the format packages. The format packages are linked into release builds, and the point of the command is that upgrading happens once in the repository instead of in every shipped binary. A format package that drops an old version ships its upgrade step here in an earlier release (`docs/en/stability.md`, "Upgrading a project").

## Alternatives considered

### Reuse save.MigrationRegistry

[The save registry](2026-11-29-save-migration-registry-1541.md) already plans adjacent steps. It works on `json.RawMessage` keyed by source version and has no notion of files, matching or canonical output. Converting authored YAML to JSON for it would lose integer and float tags (the scene encoder writes `2.0` on purpose) and key order. It stays the registry for save slots; the project registry is a separate type for authored YAML.

### Steps on each format's Go types

A step could take and return the package's document struct. Old versions would then need their own frozen struct types, since a struct of the current version cannot hold a field an old version had and the new one dropped. A YAML node can hold any version.

### Upgrade on load only

Formats such as scenes already read every old version. That leaves files at mixed versions, runs the upgrade in every build on every load, and never lets the oldest version go.

### Count every matched file as needing rewrite when it is not canonical

`-check` could also fail on formatting drift. That duplicates `game project fmt -check` and would make a project's first `game migrate` reformat every file, so only files behind their version count.

## Consequences

An engine upgrade is one `go tool game migrate` and one reviewable commit, and CI can hold every branch at the current versions with `-check`. Migrated files lose their comments, as any save through the format's encoder does; files already current keep them. The command's output changed from one line about `game.yaml` to one line per migrated file and a count. Formats beyond these three (prefabs, resources, replay recordings) are not registered yet; replay version 1, a JSON form whose decoder is in history (commit 985090432), needs a step that converts JSON to the version 2 YAML. A format whose author changes `CurrentVersion` must add a step here or `TestBuiltinReachesCurrentVersions` fails.
