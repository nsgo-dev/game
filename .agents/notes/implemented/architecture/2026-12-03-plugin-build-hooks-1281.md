# Agent Note: Plugin build hooks for the release screen and game release

Status: implemented

## Problem

Neither release path had a place for plugin code to run. The editor's Build and Release screen walks a fixed list of steps per preset (`defaultStepsForPreset`, `executePresetBuild` in `pkg/editor/build_release.go`), and `go tool game release` (`internal/gamecli/release.go`) runs `nsgo build` straight from a `releaseplan.Plan`. Plugins that need to generate data, validate content, strip debug assets or post-process exports had to fall back to ad hoc scripts that the screen and CI ran differently. On top of that, `go tool game` is this repository's binary: it cannot call Go functions of plugins it does not link, while a project's own editor command (`cmd/editor` or a `gameeditor`-tagged main, found by `projectEditor`) does link them ([editor-plugin-contract-lifecycle-1273](2026-12-01-editor-plugin-contract-lifecycle-1273.md)).

## Decision

- **Contract in `pkg/editor`**: `Plugin.BuildHooks` holds `Before(ctx, BuildInfo) error` and `After(ctx, BuildInfo, []BuildArtifact) error`. `BuildInfo` carries the project directory, the preset platform (empty for one build of several platforms), the `nsgo build` targets, the absolute output directory, the channel and `DryRun`. `BuildArtifact` is an entry directly inside the output directory after the build (path and whether it is a directory), sorted by name; it is the same rule on both paths, so neither depends on the per-platform package locator. Hooks receive no `*Editor` and are documented to run off the editor goroutine: on the release screen the hooks are captured on the editor goroutine when the build starts (`activeBuildHooks`) and run on the build goroutine.
- **Order and visibility**: hooks run for plugins that are on, in `plugins:` order (`activePlugins`), stopping at the first error, which is a `*BuildHookError` naming plugin and phase. On the release screen they are two steps, `BuildStepPluginsBefore` between Check and Compile and `BuildStepPluginsAfter` after Measure; each step exists only while some active plugin sets that phase's hook, so projects without hooks keep the six built-in steps. Plugin steps run their hooks even when `Editor.ReleaseStepRunner` overrides the built-in steps.
- **Write boundary**: hooks write through `BuildInfo.WriteFile`, which resolves symbolic links of existing directories and refuses paths outside both the project and the output directory (`ErrBuildHookPath`), and refuses data that is neither UTF-8 text without NUL bytes nor a media file by extension (`ErrBuildHookBinary`), following AGENTS.md's text rule. In a dry run it validates and writes nothing. Go cannot sandbox a function, so this is the sanctioned path rather than an enforcement of every `os` call.
- **Headless runner**: `editorcmd.Run` gains `-build-hook before|after -build-info <file.json>`, exclusive with the other non-window modes. The JSON file (`editorcmd.MarshalBuildInfo` / `ParseBuildInfo`) is a wire format between `game release` and the editor command: `version: 1`, fixed field order, unknown fields and trailing data refused, absolute `projectDir` and `outputDir` required. The runner builds the editor with `New` (registering the plugins), opens the project, warns on stderr about listed plugins that are not on (refused under `RequirePlugins`), prints `build hooks <phase>[ (dry run)]: <names>` or `none` on stdout, and runs `Editor.RunBuildHooks`.
- **`game release`**: when `game.yaml` lists plugins (`plugins:`, or `editor.plugins` in version 1), it runs the project's editor command with `-build-hook before` before each preset build's `nsgo build` and `-build-hook after` for each preset build after verification, deliveries and the credits file, writing the build info to a temporary file it removes afterwards. `-dry-run` runs both phases with `DryRun: true` around the printed command. A project listing plugins without an editor command skips hooks with a note; a project listing none never starts the editor command, so releases without plugins pay no `go run` cost.

## Alternatives considered

### Let hooks return the files they wrote and validate them afterwards

The runner would check each reported path against the project and output directories. Rejected because a file is already written by the time it is reported, so a path outside both could only be detected, not prevented; `WriteFile` refuses before writing.

### Snapshot the project and output directories around each hook

Diffing the trees would catch writes made with `os` directly. Rejected for cost (walking `resources/` and the output on every hook) and because it still could not see writes elsewhere on disk.

### Pass artifacts from game release in the build info file

`game release` could list the output itself and send it in the JSON. Rejected so the artifact rule lives in one function (`buildArtifacts`) used by both the screen and the headless runner, which reads `outputDir` from the same file.

### Run hooks once for the whole release instead of per preset

One call per phase with every target would mean fewer editor command runs. Rejected because presets can write to separate output directories with their own tags and asset filters, and the release screen already builds one preset at a time; per-preset calls keep `BuildInfo` identical on both paths.

## Consequences

- Plugin build-time code lives in the editor entry package and never ships in the game, and the release screen and CI run it the same way.
- Each preset build with hooks costs two runs of the project's editor command under `game release` (cached by the Go build cache after the first).
- A plugin that writes with `os` directly bypasses the path and text checks; the docs name `WriteFile` as the only supported way.
- The editor's older Export panel (`StartExportBuild`) does not run build hooks; only the Build and Release screen and `game release` do.
