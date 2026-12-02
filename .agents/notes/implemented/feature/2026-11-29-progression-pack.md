# Agent Note: Level-pack progression format

Status: implemented

## Problem

Puzzle and arcade games need a small authored level-pack contract that keeps level IDs, star targets, and unlock thresholds stable across saves and tools.

## Decision

`pkg/progression` defines a version-one YAML pack with unique level IDs, one-to-three star targets, and explicit star thresholds. Parsing uses known fields and canonical encoding, while `Unlocked` applies the threshold without consulting a clock or global state.

## Alternatives considered

Keeping unlock rules in a template would duplicate validation across games. Using a generic map would permit misspelled fields and make canonical round trips unreliable.

## Consequences

Future level-select templates can build saves and UI on this format. Per-level scoring, multi-pack manifests, cloud-merge saves, and `gameui.LevelSelect` landed in [Level-pack manifest, progression saves, cloud merge, and virtualized level select](2026-12-02-progression-level-packs.md).
