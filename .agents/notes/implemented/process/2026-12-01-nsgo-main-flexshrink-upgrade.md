# Agent Note: Build against NSGo main across the FlexShrink type change

Status: implemented

## Problem

NSGo main changed `core.Style.FlexShrink` from a `float32` to a `core.FlexShrink` (nsgo-dev/nsgo#2739) and made growing boxes, scroll views along their scroll axis and the auto-sized boxes around them shrink when they set no factor. The game layer still required NSGo v0.4.0 and wrote 906 numeric factors, so any project that needed NSGo main (for `nsgo.WindowMaximized`, nsgo-dev/nsgo#2822) failed to build `pkg/scene` and `pkg/editor`.

The templates add a second constraint. A game made with `game new` from a checkout requires the game module at the CLI's own version and embeds that version's template code, so once main requires NSGo main the template code must compile against it. CI's `templates` job builds each template against the game version its `go.mod.tmpl` pins instead, and no published game version built against NSGo main yet.

## Decision

Every numeric factor keeps its value in the new form: `FlexShrink: 1` becomes `core.Shrink(1)` and `FlexShrink: 0` becomes `core.NoShrink`, in code, the embedded template copies, the docs and the nsgo-game skill. The upstream guidance to drop `FlexShrink: 1` beside `FlexGrow: 1` is not applied in this change: the explicit form leaves the factor each box had, and boxes that set none take NSGo's new default.

The change lands as two commits. The first moves the game layer, tools and examples to NSGo main and migrates every factor, the templates' code included. The second pins every template's `go.mod.tmpl`, and the copies under `internal/gamecli/_templates/projects`, to the first commit's pseudo-version of the game module (v0.3.1-0.20261201021414-a2876d276c9e) with NSGo main, and regenerates their `go.sum` with `GOWORK=off go mod tidy`. GitHub keeps the pull request's head commits reachable, so the proxy can serve that pseudo-version after a rebase merge rewrites the commit on `main`; the release step repins the templates to the released version, as [the template pin policy](2026-12-02-release-template-pin-policy.md) requires.

## Alternatives considered

- Drop `FlexShrink: 1` wherever `FlexGrow` is set, as NSGo's commit message suggests. It gives shorter code, but it is a separate cleanup whose result depends on the parent's direction and on NSGo's wrapper rule, and it would mix layout review into a dependency upgrade.
- Leave the templates on the old pins and repin them after merge, as the v0.4.0 upgrade did with a follow-up commit. It keeps this change smaller, but between the two merges the templates CI job fails and `game new` from `main` writes projects that do not build.

## Consequences

A project on NSGo main can depend on the game layer, and every template builds both in the workspace and against its pin. The game layer can no longer be used with NSGo v0.4.0, so a project on the last NSGo release must stay on the last game release until NSGo tags the change. The templates pin a game commit that is not on `main` until the next release repins them.
