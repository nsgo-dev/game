# Agent Note: Starter template localization

Status: implemented

## Problem

The starter template hard-coded its score label, interaction hint and reset button, so new projects had to rewrite UI code before they could translate their first screen.

## Decision

Embed versioned English and Simplified Chinese `l10n` tables in the starter module. Select the matching primary language from the device locale at startup and resolve every starter HUD string, including the formatted score, through the catalog.

## Alternatives considered

Keeping literals in Go would preserve the smallest file count but would leave the default template with no localization path. Adding a settings override is deferred to the shared template settings work in #1783.

## Consequences

Starter projects have a concrete translation table and a locale-selection test. The existing visual novel remains the reference for saved language overrides and additional localized assets.

## Verification

`go tool nsgo test ./...` passes the starter game tests apart from the pre-existing canonical `game.yaml` version mismatch on the current toolchain. The new Chinese locale test passes.
