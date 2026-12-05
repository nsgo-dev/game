# Agent Note: Build against NSGo main after its move to moejs

Status: implemented

## Problem

A project that needs NSGo main at 93838ce, such as one that needs `miniprogram.MenuButton` (nsgo-dev/nsgo#3202), cannot build the game layer: NSGo renamed `ui.Command.Empty` to `EmptyText` and gave `Empty` to a node, so `pkg/editor` fails to compile. Moving the game layer to that NSGo also fails seven tests, each for a different NSGo change since 6e65ef6:

- The generated-project tests run `go` with `GOPROXY=off` in projects made from the templates, whose `go.sum` still listed NSGo 6e65ef6's dependencies, while the game layer they replace in now requires 93838ce, whose `cmd/nsgo` needs newer `oauth2`, `go-diff` and `compute/metadata`.
- `tsx` runs on moejs instead of goja (f6472a4b7). A plugin call's result arrives as JSON values, as `Plugin.Call` documents, so `modInfo().capabilities` comes back as a `[]any`; goja had handed back the `[]string` the host passed in.
- c06c3214a turns every JS function decoded to a `func(...) core.Node` into a node whose JS runs when core renders it, under the renderer's owner. A script plugin's panel view used to run inside `Manager.Run`, under the mod's scope; its `selection()` now runs under the editor's panel scope, where `modding.Caller` finds no mod, because `Key.Use` starts at the running owner rather than the scope it is given (nsgo-dev/nsgo#3203).
- 074923bf4 makes the software renderer run the fragment entry point a pipeline names; it used to run the first one. The billboard shader's first entry is `fs_main`, so the Sprite3D golden had recorded the opaque pre-pass blend pipeline drawing hard cutout edges instead of the blended fringe it asks for.
- 84e9ba0be makes `nsgotest.PressAt` hit the frontmost view that takes pointer input, as a pointer does, and fail when neither it nor an ancestor takes the press. The puzzle2d and match3 tests pressed at the level name above the board, which is a sibling of the board view, so the press no longer reaches it.

## Decision

Each failure is fixed where the code was wrong under the new NSGo, not by pinning around it:

- Every template's `go.mod.tmpl` and `go.sum`, and the copies under `internal/gamecli/_templates/projects`, the tools module and the examples move to 93838ce with `GOWORK=off go mod tidy`. The eight templates whose gallery test imports `pkg/tooling/storecapture/capturetest`, which their old game pin lacks, are tidied with `-e`, as their earlier `go.sum` were.
- The modding test reads `capabilities` as a `[]any`; no production code asserts a slice type on a call result.
- `modding.Manager.ProvideMod` provides a loaded mod's session on a scope, and the script plugin panel calls it on the scope of the component that shows the script's node. The node's JS runs under that scope whenever it renders, the first time and on every later change, which holds whether NSGo runs the JS at the call or at render.
- The Sprite3D golden is regenerated; the new image shows the soft fringe the texture has, which is what the pipelines under test are for.
- The template tests press at a point in the band above the board that no text covers, which the HUD's `PointerEventsBoxNone` lets through to the board, so they keep checking that a press beside the grid makes no move.

As in the [FlexShrink upgrade](2026-12-01-nsgo-main-flexshrink-upgrade.md), the change lands as two commits: the first moves the game layer, tools, examples and templates' code; the second pins every template, and its embedded copy, to the first commit's pseudo-version of the game module, since CI's `templates` job builds each template against its pin with `GOWORK=off` and no published game version builds against 93838ce. The game layer at that commit writes `game.yaml` version 2, so each template's `game.yaml` is migrated with `game migrate`, which changes only its version line; their scenes stay at the versions they have, which every game version since reads. Its pseudo-version, v0.4.0-rc.3.0.20261205013953-cf5a36b751bc, is a prerelease of 0.4.0, which the engine constraint `game plugin new` derived from the default template's pin, `>=0.4.0 <0.5.0`, refused; the constraint now opens a series at `-0` when it is derived from a prerelease of the series' first version.

## Alternatives considered

- Keep the game layer on NSGo 6e65ef6 and have the project replace NSGo. The game layer would not compile against the NSGo the project needs, so the project could not use it at all.
- Re-provide the mod's session by wrapping each returned node in a `core.Dynamic` inside `modding`. Every host that mounts a mod's node would still have to remember to go through that wrapper; an explicit `ProvideMod` call in the one component that shows the node names the requirement where it applies.
- Update the Sprite3D golden's tolerance instead of the image. The old image recorded a renderer bug; widening the tolerance would let the bug back in unseen.

## Consequences

The game layer requires an NSGo at or after 93838ce. A script plugin view's errors at render time reach the panel's `core.Catch`, which turns the plugin off as before. If NSGo resolves nsgo-dev/nsgo#3203 by making a registered function's lookup start from the scope it is given, `ProvideMod` becomes redundant for panels but stays correct. The templates pin a game commit that is not on `main` until the next release repins them.
