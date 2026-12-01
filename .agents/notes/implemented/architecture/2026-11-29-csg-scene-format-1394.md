# Agent Note: CSG scene format

Status: implemented

## Problem

Scenes could not author constructive-solid-geometry blockouts or declare whether generated geometry should receive collision data.

## Decision

`ObjectDoc.CSG` carries operation, primitive shape, dimensions and collision intent as strict text fields. The representation is independent of the eventual boolean algorithm and remains deterministic for scene tooling.

## Alternatives considered

- Encoding CSG as arbitrary component maps would lose stable schema names and editor discoverability.
- Baking immediately into binary meshes would violate text-authored scene expectations and prevent live blockout edits.

## Consequences

`pkg/world3d/csg`, `pkg/scenemodel`, `pkg/tooling/assetcheck`, and `game bake csg` now consume these scene records directly (extended with `torus`, `polygon` depth/spin/path extrusion, `mesh`, and collision layer/mask fields) to produce meshes, `TriMeshCollider` instances, and baked `.glb` models; see [2026-12-02-world3d-csg-bsp-1394.md](2026-12-02-world3d-csg-bsp-1394.md).
