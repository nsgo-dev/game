# Agent Note: csg excludes the other 3D geometry fields

Status: implemented

## Problem

An object may name only one 3D geometry source, and `validateModel` in `pkg/sceneformat/format.go` refused every pair of `mesh`, `model`, `gridMap` and `terrain`, but not `csg` with any of them (#3089). `scenemodel.Build` picks one source in a `switch` whose first case is `o.CSG != nil`, so the other field was never built, and inside a combiner the object's own geometry was skipped too. The scene loaded and the author silently lost geometry they asked for.

## Decision

`validateModel` refuses `csg` together with `mesh`, `model`, `gridMap` or `terrain` with a `FieldError` at the object's `csg` field, worded like the other pairs (`names both csg and mesh "box"; keep one`). The check lives in `validateModel`, next to the other geometry pairs, rather than in `validateCSG`, so every caller of the geometry rule gets it: `Parse`/`Validate`, the override probe in `validateOverrides`, the merged objects `Resolve` validates, and `CheckObjectModel` for editors. `game check` reports it with file and line through its usual handling of a `FieldError`. The CSG scene format itself is described in [the CSG scene format note](../architecture/2026-11-29-csg-scene-format-1394.md).

## Alternatives considered

- Build both, drawing the mesh next to the CSG result: a combiner's mesh would then sit inside or overlap its own CSG output, and a primitive's mesh would duplicate it, which is never what the author meant; the format already treats every other pair as an error.
- Let `mesh`, `model`, `gridMap` or `terrain` win over `csg` in `Build`: it only moves the silent drop to the other field.
- Report the error at the other field instead of `csg`: the existing pairs report at the field that conflicts with the one already set; `csg` is the field the rule is about here, and the issue asks for the error at `csg`.

## Consequences

A scene, prefab or override that puts `csg` and another geometry field on one object now fails to load where it used to load and drop the other geometry. No scene, template or example in the repository did this. An override cannot clear `csg` (the override field is a pointer that only replaces it), so an override that adds `mesh` or `model` to an object of another file that has `csg` is refused; the author moves the other geometry to a child object or edits the source.
