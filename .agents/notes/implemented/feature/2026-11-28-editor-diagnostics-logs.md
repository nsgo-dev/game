# Agent Note: Editor diagnostics logs and export

Status: implemented

## Problem

The editor keeps no log of its own on disk (#1949). Output from agent CLIs, builds, exports and playtests lives in panels and in-memory buffers and is gone when the editor closes, so a bug report can carry nothing beyond a screenshot, and anything a user pastes from a panel may hold API keys, tokens, home paths and project names.

## Decision

`pkg/editor/diaglog` owns the log files, the redaction rules and the diagnostics zip; `pkg/editor` owns where they live and the Help command.

- **Log files**: a `diaglog.Writer` writes one stream (`editor`, `agent`, `mcp`, `build`, `game`) to `<dir>/<stream>.log` as JSON lines `{"time","stream","msg"}`, text as every file the editor writes for itself is. It opens the current file in append mode on the first write, so a new editor run continues the old file instead of rotating it away. Before a record would take the current file past `maxBytes` (default 4 MiB) it shifts `<stream>.log` to `.1`, `.1` to `.2` and drops the file past `maxFiles` (default 3, the current file included). A message is cut at 64 KiB on a rune boundary and ends in `<truncated>`. The Writer is also an `io.Writer` that splits on newlines, holds an unfinished line until the next write or `Close`, and drops the rest of an over-long line up to its newline, so a child's stdout or stderr can be teed into it. One mutex covers redaction, rotation and the write, so concurrent writers produce whole lines.
- **Redaction** (`diaglog.Redactor.Redact`) runs on every message before it is written and again on every file at export, so a file an older or misconfigured writer left unredacted still leaves the machine redacted. Order: exact secrets (the built-in agent's key from the secret store or first-run screen) become `<redacted>`; then the project root, data directory and home directory, in their native, slash and JSON-escaped forms and longest first, become `<project>`, `<data>` and `<home>`, so a project inside the home directory keeps its own placeholder and a Windows path inside a JSON line is still found; then PEM private keys, bearer tokens, `Authorization`/`Proxy-Authorization`/`Cookie`/`Set-Cookie` values (up to the end of the line or a quote, so a JSON line stays valid), `NAME=value` for upper-case names containing `KEY`, `SECRET`, `TOKEN` or `PASSWORD` (the name is kept for diagnosis), the `sk-`, `ghp_`/`gho_`/…, `github_pat_`, `xox?-`, `AKIA` and `AIza` key prefixes, URLs reduced to scheme and host (user info dropped), and email addresses. Redacting redacted text changes nothing.
- **Export**: `diaglog.Export(logDir, w, manifest, redactor)` writes `manifest.yaml` first, then each `<stream>.log` and `<stream>.log.N` in `logDir`, sorted by name; other files in the directory are ignored. `manifest.yaml` is a versioned YAML format (`diaglog.ManifestVersion = 1`) listed on the File Formats page as `editor/diaglog`, read by `ParseManifest` with unknown fields, a second document and other versions refused as `*loaderr.Error`, and checked by `formattest.Run`. `Export` fills `entries` with each file's name and redacted size.
- **Editor**: the log directory is `Editor.DiagnosticsLogDir`, else `<os.UserCacheDir>/nsgo-game-editor/logs`; the data placeholder covers its parent. `Editor.WriteDiagnostics(w)` builds the zip with the editor's redactor and a manifest from `debug.ReadBuildInfo` (game and NSGo module versions), `runtime` and the open `game.yaml`'s `version`. The Help command `help.exportDiagnostics` builds the zip in memory and hands it to `core.Scope.SaveFile` with the name `nsgo-game-editor-diagnostics-<UTC date and time>.zip`, so the user chooses where it goes; the status bar reports the saved path or the error. Nothing is uploaded.

## Scope of this change

The editor's child processes (agent runners, asset and device builds, exports, release publishing, code review test runs, playtests) are not yet routed into `diaglog.Writer` streams, and `redactSecret` in `agent_builtin.go` and `redactSecrets` in `build_release_publish.go` still do their own exact-value replacement. Wiring them is the remaining part of #1949; each call site tees its existing output into a Writer without changing what its panel shows.

## Alternatives considered

### Write the zip into the log directory and report its path

Strongest argument: it works without a window and needs no dialog. Rejected: the user then has to find a file in a cache directory before attaching it to an issue, and the issue asks for a file saved where the user chooses. `WriteDiagnostics` keeps the headless path for tests and tools.

### Uploading diagnostics automatically

Strongest argument: support gets reports without the user attaching anything. Rejected: it breaks the editor's local-data boundary and needs consent (#1647) and a service; export only writes a file.

### Rotate on every editor start

Strongest argument: each run starts in a fresh file. Rejected: with three files kept, three quick restarts would push the run that failed out of the trail; appending and rotating by size keeps the newest bytes whatever the number of runs.

### Redact only at export

Strongest argument: one pass, and the files on disk stay complete for local debugging. Rejected: the files sit in a shared cache directory and are read by tools other than the export; redacting at write time keeps secrets off disk, and the second pass at export covers files written before a secret was known.

## Consequences

Diagnostics stay local, bounded (at most `maxFiles × maxBytes` per stream) and readable as text. Redaction over-masks some text that only looks like a secret (a prose `Cookie:` line, any `https://` path), which costs detail in a report but never leaks it. The export holds the whole zip in memory before the save dialog, bounded by the rotation limits. Until the child processes are wired, an export from a fresh install holds only `manifest.yaml`.
