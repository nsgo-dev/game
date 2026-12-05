# Agent Note: Deterministic fur generation and scene override merging

Status: implemented

## Problem

Fur settings need deterministic mesh sampling and validation, while scene inheritance and object overrides must preserve fur data without aliasing or dropping fields during merges.

## Decision

Fur generation samples mesh triangles using the configured seed and validates finite, bounded parameters before producing vertices. Scene format cloning and override application deep-copy `FurDoc`, and merge logic treats fur fields as a structured component so independent color edits can merge with the remaining settings.

## Alternatives considered

Keeping fur as an opaque pointer would be simpler, but it loses non-conflicting edits when two scene branches change different fur fields. Sharing pointers would reduce allocations, but allows resolved scenes and overrides to mutate one another.

## Consequences

Fur output remains reproducible and invalid input fails before mesh construction. Scene merges retain more user edits and clone boundaries are safe, at the cost of explicit fur merge and clone code.
