# Agent Note: Stability and release version policy

Status: implemented

## Problem

Package moves, NSGo types in stable signatures and release version references were described in separate places or left implicit. Package documentation could therefore disagree with the bilingual stability table, and a release depended on manually editing a growing set of version files.

## Decision

The stability policy defines forwarding and deprecation requirements for stable package moves, documents how NSGo signature changes are announced, and requires every experimental package comment to identify its status. `TestStabilityTable` checks those comments. `go run ./tools/changelog bump X.Y.Z` updates the release version files from one validated version, including the README compatibility tables, bilingual indexes, editor manifest and template game-module pins; the website reads the version from the tags instead (`2026-12-01-website-release-version-from-tags.md`).

## Alternatives considered

- Keeping version edits as a checklist was familiar, but it already allowed release files to drift and could not be tested for completeness.
- Adding package status only to the website would leave `go doc` and pkg.go.dev without the policy context, so the package comments and stability table are checked together.

## Consequences

Release preparation has one deterministic version-update command and tests for every file family it edits. Experimental package comments add a small amount of API documentation, while stable package moves and NSGo signature changes have explicit migration and changelog requirements.
