# Agent Note: cloth3d scene component schema

Status: implemented

## Problem

`pkg/physics3d` has an XPBD cloth solver (`SoftWorld`, `ClothConfig`, `AddCloth`), but a scene file has no way to declare a cloth (#3268). The first piece of that issue is the on-disk contract: once `cloth3d` ships as `version: 1`, scene files depend on its field names, defaults and bounds, so a contract that differs from the one the issue specifies can only be fixed later by breaking files or bumping the version.

## Decision

`pkg/sceneformat` registers `cloth3d` with the other built-in physics components (`Cloth3DComponent` in `physics.go`), with the fields #3268 proposes and no more:

- The grid lies in the object's local XZ plane, centered on its origin like `mesh: plane`, row 0 on the -Z edge and column 0 on the -X edge. There are no origin or axis fields: the object's transform places the cloth, so a zero or skewed axis cannot be written.
- `cols` and `rows` are bounded to `1..ClothMaxCells` (128), so a file cannot ask `AddCloth` for billions of particles. `width`, `height`, `mass` and `particleRadius` have small positive minimums, because `AddCloth` silently replaces non-positive values.
- Every default is the value the simulation uses: `friction` 0.4, `bendCompliance` 0.01, `substeps`/`iterations` `physics3d.DefaultSoftSubsteps`/`DefaultSoftIterations`, `rate` 60. A file that omits a field therefore means what will be simulated, and a builder passes resolved values through unchanged.
- `pins` is a string list restricted to `topLeft`, `topRight`, `bottomLeft`, `bottomRight`, `top`, `bottom`, `left`, `right`. To check the names with file, line and column, `Field.Enum` now also applies to each element of a `FieldStringList`, and the JSON Schema puts the enum on `items`.
- Wind is `windX`/`windY`/`windZ`, not the `wind: [x, y, z]` sequence the issue sketches: the component registry has no 3-vector field kind, and every other 3D component spells vectors as per-axis scalars (`offsetX`/`offsetY`/`offsetZ` on `collider3d`, `vx`/`vy`/`vz` on `body3d`).
- `cloth3d` takes part in named-layer validation (`isLayeredPhysicsComponent`), and `validateModel` refuses it on an object that also sets `mesh`, `model`, `gridMap` or `terrain`, because the cloth is the object's geometry.

The editor files `cloth3d` under PHYSICS (`ComponentCategoryOf`), and `assetbuild` treats it as a built-in component whose strings are layer and pin names, not text for font subsets.

Building a `SoftWorld` from the component in `scenemodel.Build`, the deterministic `SimulateTo` time API and drawing the deforming mesh are not part of this change; the docs say that the component is only validated for now. This relates to `.agents/notes/implemented/feature/2026-11-25-scene-physics-components.md`, which defines the other six components and their versioning, and `.agents/notes/implemented/feature/2026-11-25-physics-xpbd-softbody.md`, which defines the solver.

## Alternatives considered

- **Mirror `physics3d.ClothConfig` field by field** (`originX`..`axisVZ`, `totalMass`, four `pin*` booleans) — it is the smallest mapping to the runtime API, but it lets a file write values `AddCloth` overrides without a word (zero axes, zero friction becoming 0.4, zero bend compliance becoming 1.0), cannot express edge pins, has nowhere for substeps, iterations, wind or rate, and contradicts the contract the issue and its consumer (kiln-app) expect.
- **Refuse `cloth3d` until the scenemodel build and render path lands** — a file could then never declare a cloth the runtime ignores, but the contract could not be reviewed or authored against, and the remaining work in #3268 would carry the schema too. The docs and changelog state instead that the component is validated but not built or drawn yet.
- **A `wind: [x, y, z]` sequence** — it matches the issue text, but needs a new field kind with its own editor control and JSON Schema shape for one field, where per-axis scalars already are the convention.

## Consequences

- **Benefits**: the version 1 contract matches #3268, so the runtime work can read resolved fields straight into `ClothConfig`, `SoftWorld.Substeps`/`Iterations`/`Wind` and a fixed step of 1/`rate` without changing the file format. Any `FieldStringList` can now be restricted to a fixed vocabulary.
- **Costs and known limits**: until the runtime lands, a scene with `cloth3d` loads and draws nothing for it. `AddCloth` still maps `bendCompliance: 0` to 1.0 and `friction: 0` to 0.4, so the builder has to handle those values explicitly (for example by setting constraint compliance after `AddCloth`) or the file will again say something other than what is simulated. Revisit this note if the builder needs a field the schema lacks, since that means a version 2.

## Verification

`go tool nsgo test -run Cloth3D ./pkg/sceneformat/` covers the defaults, the JSON Schema pin enum, a load and save round trip, and refusal with file, line and column of out-of-range `cols`/`rows`/`width`/`height`/`version`, unknown pins, fields and layers, and `cloth3d` with `mesh`.
