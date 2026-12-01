# Agent Note: Template residue warnings in game check

Status: implemented

## Problem

A project made from a template can ship with the template's rules, data, name and README unchanged, presented as a new game, and nothing in `game check` says so. Issue #1960, part of #1923; it depends on the `origin` record of #1956, which PR #2029 implements in `game new`.

When the origin's path and module identify different templates, either comparison could report residue from the wrong template.

## Decision

`project.File` gains `origin` (after `appVersion`) with the shape #2029 writes, `kind`, `source` and `path` (the template's name), plus `keep`, the list of warnings to leave out (`rules`, `data`, `name`, `readme`, `credits`; any other value is refused at its line by `project.Validate`). The shape and the `kind`/`source` validation copy #2029's, so whichever of the two merges second resolves a conflict that is a union of the same fields.

`internal/templateresidue` holds the shared template residue checker used by both `internal/gamecli/check_template.go` and `pkg/editor/problems.go`. It resolves an origin of kind `template` against the registered templates (by `path`, or by `source` module when there is no path). A known template module in `source` must agree with any recorded `path`. An origin whose source is outside the registry can still resolve by its path. A template entry without `Files` produces no warnings. The checker compares files byte for byte:

- rules: `.go` files other than `main.go` (rendered by `game new`) and `_test.go`; data: `.yaml`, `.yml`, `.json`, `.csv` and `.yarn` files other than `game.yaml`, `nsgo.yaml`, `game.index.yaml`, `playtest.yaml`, `brief.yaml`, `template.yaml`, `*.touch.yaml` and `.vscode/*`, which are settings, recordings, debug configurations or layouts rather than game data. The unchanged ones are listed together in one warning at the `origin` line of `game.yaml`.
- `name`, and `window.title` when the template sets one, still equal to the template's `game.yaml`, at their lines.
- `README.md` and `CREDITS.md` still equal to the template's.

In the CLI, the warnings stay out of `assetcheck.Report` and are printed as `file:line: warning: message` after the problems, also when the project has its own editor command; they never change the exit status, and the summary line counts them.

In the editor, `editor.ProjectTemplate` carries optional `Module` and `Files` fields populated from the CLI's embedded templates in `internal/gamecli/editor.go`. `pkg/editor/problems.go` runs `templateresidue.Check` over the live overlay filesystem (including unsaved editor documents) and appends each finding with the `"warning: "` prefix that `ProblemsView` already renders with Spec warning styling and separate error/warning header pills. `pkg/editor/editormcp`'s `game_check` tool returns those rows with `severity: "warning"` and reports separate problem and warning counts in its text summary (`No problems, N warnings:` when only warnings are present).

## Alternatives considered

- A changed-line threshold: tolerant of whitespace edits but fuzzy and more code; exact comparison is cheap and needs no tuning. Byte comparison instead of SHA-256 digests gives the same answer without hashing, since both sides are in memory.
- A `Warning` field on `assetcheck.Problem` (the first version of this PR): it changed `Problem.String` and made `Report.OK` and `Summary` count advisory findings as problems for every other caller. Keeping residue outside `assetcheck.Report` leaves the package's contract unchanged while sharing `internal/templateresidue` between the CLI and the editor's Problems panel / MCP `game_check`.
- Embedding the template files directly in `pkg/editor`: would add ~3.6 MB of embedded templates to every `pkg/editor` test binary and custom game editor binary. Passing `Module` and `Files` through `editor.ProjectTemplate` via `SetProjectTemplates` keeps the embedded templates in `internal/gamecli` while letting `game editor` and tests supply any template set cleanly.
- Comparing against a template fetched from the module proxy at a recorded version: neither `game new` nor #2029 records a version, so the comparison uses the templates of the running CLI, which can report a file changed upstream as edited, never the reverse.
- Always using the path preserves older origin records but can produce warnings for the wrong template when the module clearly identifies a different one. Requiring a recognized module for every origin with a path would drop those older records. The agreement check applies only when the module identifies an embedded template.

## Consequences

Projects without an origin, with an origin of another kind, or with unresolved or conflicting template identifiers get no residue warnings. `game new` records both the template path and its module for generated projects, and `game check`, the editor's Problems panel, and the editor MCP `game_check` tool all report the same advisory warnings without failing `game check`. Custom project editor commands built only with `editorcmd.New` (outside `game editor`) do not embed the CLI's templates unless they call `SetProjectTemplates` with template `Files`.
