# Agent Note: promote math3d to stable

Status: implemented

## Problem

`pkg/math3d` is the base of every 3D package (`scene3d`, `camera`, `physics3d`, `render3d`, `particles`, `text` and others), and none of them can become stable while it is experimental, because a stable package imports only stable ones. The review in #3124 asked whether its API would freeze badly before promoting it.

## Decision

`game/pkg/math3d` is stable from the release after this change: its row in `docs/en/stability.md` and `docs/zh/stability.md` says so, its package doc comment no longer opens with the experimental sentence, and the agent skill lists it among the stable packages.

It meets the promotion rules: it imports nothing from the module, `math3d.md` exists in both languages, and `examples/lantern3d` uses it. Its exported API is frozen as it is:

- `Curve3D` keeps its nine methods. `camera.Path3D` and `scenemodel`'s Bézier path implement it outside the package, so no method can be added later; a need for derivatives gets an optional interface that callers type-assert, not a new method.
- The duplicate spellings (`PerspectiveZO`, `OrthoZO` and `FrustumFromMat4ZO` beside their unsuffixed names, `Mat3FromMat4` beside `Mat4.Mat3`) stay. Removing one later goes through a `Deprecated:` paragraph and a minor release, which costs the same before or after promotion, so they do not hold it back.
- Direction helpers (`Vec3Up`, `Vec3Forward`) and unit axes (`Vec3UnitX`, `Vec3UnitZ`) are not duplicates: `Vec3Forward` is -Z while `Vec3UnitZ` is +Z.

## Alternatives considered

- Adding `Derivative` to `Curve3D` before promoting. Every built-in curve has it, so the interface would be more complete; but it breaks the two implementations outside the package for a method no caller of the interface needs today.
- Promoting `math3d` together with `scene3d`. `scene3d` still has API changes to make (#3124), and holding `math3d` back for them would also hold back every other 3D package's promotion.

## Consequences

- `scene3d`, `physics3d`, `particles` and `text` no longer wait on `math3d` to become stable; each still has its own items in #3124.
- A change to `math3d`'s exported API now needs a deprecation period, enforced by the `api` job in `check.yml`.
