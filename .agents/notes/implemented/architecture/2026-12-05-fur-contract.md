# Agent Note: Static fur scene contract

Status: implemented

## Problem

Static fur settings need a reviewable, deterministic scene representation and runtime mesh generation without coupling scene parsing to renderer internals.

## Decision

Use a versioned YAML `FurDoc` for strand settings and expose `scenemodel.GenerateFurMesh` to generate deterministic ribbon strands from a base mesh. Clamp segment count and reject invalid settings before allocation.

## Consequences

Fur strands are reproducible from the document seed and can be tested without a GPU. Rendering integration can consume the generated mesh later while the scene format remains independent.

## Alternatives considered

Embedding fur generation in scene parsing was rejected because it would couple document validation to mesh and renderer internals. Nondeterministic random generation was rejected because builds and reviews must be reproducible.
