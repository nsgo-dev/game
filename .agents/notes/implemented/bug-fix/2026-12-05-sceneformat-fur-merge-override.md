# Agent Note: Sceneformat fur merge and override independence

Status: implemented

## Problem
Fur data was merged as an opaque scene-3D value and the resolver accidentally applied fur only while applying a decal override. Independent fur field edits could be lost, and a fur-only override could be ignored.

## Decision
Scene merges combine every FurDoc field independently when all three sides contain fur data, while retaining whole-value semantics for additions and removals. Object override application handles fur in its own branch, and reflection-based coverage supplies a valid FurDoc so every overridable object field is exercised.

## Alternatives considered
A whole-value fur merge is simpler, but loses non-overlapping edits to count, length, colors, and other fur parameters. Coupling fur assignment to the decal branch avoids another conditional, but makes behavior depend on an unrelated override.

## Consequences
Independent fur edits and fur-only overrides now resolve predictably, with regression coverage for both merge and reflection-driven override application. The merge implementation has one additional field-aware helper to maintain as FurDoc evolves.
