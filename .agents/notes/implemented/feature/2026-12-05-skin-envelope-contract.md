# Agent Note: Automatic skin envelope contract

Status: implemented

## Problem

Scene authors need a reviewable text format for binding procedural meshes to scene joints without embedding binary rig data.

## Decision

Scene version 4 adds an optional `skin` object to mesh and CSG objects. It names a unique ordered chain of up to 64 scene object IDs and accepts non-negative `radius` and `subdivisions`. A zero radius delegates to the mesh-derived default. The contract rejects model objects, missing geometry, duplicate or empty joints, and use in older scene versions. Resolve and three-way merge clone the value so overrides remain deterministic and do not alias source documents.

## Consequences

Editors and runtime tools can validate the envelope before building, and YAML round trips preserve it through inheritance and overrides.

## Alternatives considered

A separate binary rig asset would make small procedural bindings harder to review. Allowing arbitrary joint counts or duplicate IDs would make runtime palette and chain resolution ambiguous.
