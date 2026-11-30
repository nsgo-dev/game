# Agent Note: Template residue audit coverage

Status: implemented

## Problem

The merged template residue checker already compared rule/data bytes, project name and window title, README and credits, and respected `origin.keep`, but its tests did not explicitly lock down every category or the distinction between source-only origins and a mismatched recorded path.

## Decision

The focused `check_template` tests cover category suppression, including `keep: [name]`, and require a source-only origin and a path with an unrecognized module to produce warnings for the expected template. An origin with a path that fails to match its recognized module produces no warnings, whether that path names another embedded template or an unknown one. The [template residue decision](../feature/2026-11-28-template-residue-warnings.md) records the compatibility rule.

## Alternatives considered

Keeping the path-first lookup unconditionally preserves previously accepted origins but also produces warnings for fixtures with conflicting known identifiers. Adding a second checker would duplicate the existing warning path and make `game check` report inconsistent origins.

## Consequences

Future changes to `originTemplate`, category filters or warning fields must preserve the complete acceptance matrix. The warnings remain advisory and continue to leave `game check` successful.

## Verification

`go tool nsgo test ./internal/gamecli -- -run '^(TestTemplateResidueKeepAndOtherOrigins|TestCheckWarnsAboutTemplateResidueWithoutFailing|TestOriginRefusesUnknownKeepWithItsLine)$'` covers origin selection, suppression and CLI output. The conflicting-origin case produces four warnings with the prior lookup and passes with the current lookup. `go tool nsgo check ./internal/gamecli` checks the CLI package.
