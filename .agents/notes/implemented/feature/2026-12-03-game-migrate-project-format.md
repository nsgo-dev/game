# Agent Note: game migrate dry run

Status: implemented

## Problem

`game migrate` upgrades a version 1 `game.yaml` to version 2 and has `-check` for CI, but an author upgrading a project had no way to see whether the real command would rewrite the file without running it. Issue #1541 asks for `-dry-run` as part of a wider migration command; the format registry it proposes does not exist yet.

## Decision

Add `-dry-run` to `game migrate` as a mode of the same `migrateGameYAML` path the real run uses (`migrateWrite`, `migrateCheck`, `migrateDryRun`). The dry run resolves plugin modules, accepts a directory or a `game.yaml` path, and reports `would migrate <path> to version 2` exactly when the real run would write. It writes nothing and exits 0. `-dry-run` joins `-check` in the flag-hoisting table, so it may follow the positional argument. `-check` and `-dry-run` together are a usage error.

`game migrate` stays a version 1 to version 2 upgrade. It does not reformat a valid version 2 file, and `-check` does not fail on formatting drift; `game project fmt` and `game project fmt -check` already own canonical formatting.

## Alternatives considered

An earlier revision of this change ran `-dry-run` through a separate function that parsed with `project.Parse` and compared against `project.Encode`. It disagreed with the real run: it reported valid version 2 files with comments as changing, set every migrated plugin's module to the project ID instead of resolving it from `plugin.yaml` or `go.mod`, and failed on a `game.yaml` path target. It was removed.

Making `game migrate` canonicalize every version 2 file was rejected for now: it would strip comments and reorder keys on every project's next migrate, and it duplicates `game project fmt`.

## Consequences

The dry run can never disagree with the real run, since both share one code path and differ only at the write. A future migration registry for other formats (#1541) adds files to the same modes.
