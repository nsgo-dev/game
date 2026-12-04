# Agent Note: Save migration registry contract

Status: implemented

## Problem

Save migrations were stored as an unvalidated map of functions. Callers had to discover missing version steps at load time, and there was no reusable way to plan or validate a complete upgrade path before opening a project.

## Decision

`MigrationRegistry` validates source versions and non-nil functions, exposes a deterministic `Plan`, and applies adjacent migrations in ascending order while rejecting invalid JSON results. Existing `save.Store` migration behavior remains unchanged and can adopt the registry's map when integrating project-wide format migration.

## Alternatives considered

### Let Store discover gaps during Load

This preserves the current API but delays configuration errors until a player's old save is opened. Planning makes the release's migration chain inspectable before runtime.

### Decode every format in the registry

The registry cannot know game-specific save structures. It keeps the existing raw JSON `Migration` contract and validates only the wire boundary, leaving domain decoding to each step.

## Consequences

Games can validate and run complete adjacent save migration chains. Authored project files (`game.yaml`, scenes, cutscenes) use the separate YAML-based [format migration registry](2026-12-04-format-migration-registry-1541.md), which explains why it does not reuse this one.
