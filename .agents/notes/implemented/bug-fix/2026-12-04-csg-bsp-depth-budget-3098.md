# Agent Note: CSG BSP depth budget follows primitive resolution

Status: implemented

## Problem

`pkg/world3d/csg` rejected boolean operations once recursive BSP construction or clipping reached depth 256. Convex primitives can create one BSP level per face because every candidate plane classifies the remaining faces on the same side. The default 24-by-12 sphere has 288 triangles, so a normal sphere boolean returned `ErrComplexityLimit` before reaching the polygon budget.

## Decision

The BSP depth guard allows 65,536 levels, above the face count of every built-in primitive (the largest, a maximum-resolution capsule, has about 33,000 faces), so a convex primitive never fails on depth. The polygon-operation budget increases to one million charges because default sphere subtraction exceeds the old 250,000 charge through repeated clipping despite producing a small result. Both construction and clipping retain finite depth and operation bounds. The two limits now return distinct wrapped errors (`errDepthLimit`, `errPolygonBudget`), both matching `ErrComplexityLimit` with `errors.Is`, and the budget message tells the author to lower the segments or rings of high-resolution primitives.

Building and clipping a convex run of n faces charges about n*n/2 (each BSP level charges its remaining polygons and removes one plane), so the budget, not the depth guard, is the binding limit: it is reached at roughly 1,400 faces. Measured on the change: unions of a 2 x 2 x 2 box with a 24 x 12 sphere, a 32 x 16 sphere and a default capsule succeed; a 32 x 16 capsule and 48 x 24, 64 x 32 and 128 x 64 spheres return the polygon budget error. Regression tests cover default sphere union and subtraction, and assert that sphere, capsule and torus at the maximum resolution either succeed or stop on the polygon budget, never on depth.

## Alternatives considered

- Keep the depth at 256 and lower default primitive resolutions. This avoids deeper recursion but changes authored geometry and leaves high-resolution capsules and tori broken.
- Remove the depth guard and rely only on the polygon budget. This removes protection against malformed inputs producing an excessively deep recursive call chain, so the guard remains with a larger bound.
- Keep the old polygon-operation budget. This preserves the previous work ceiling but still rejects the default sphere subtraction, so the budget increases to one million charges while remaining finite.
- Keep a convex run in one node and test it as a convex cell, so building and clipping a convex primitive costs O(n) per query instead of O(n*n). This would make maximum-resolution primitives work but changes the core BSP algorithm, so it is left for a follow-up on #3098.
- Raise the polygon budget further. Maximum-resolution primitives need hundreds of millions of charges, seconds of CPU per boolean on hostile input, so the budget stays at one million.
- Rewrite BSP construction and clipping iteratively. This would eliminate recursion depth concerns but expands the change substantially without being required for the built-in primitive limits.

## Consequences

Default-resolution spheres, capsules and tori can participate in booleans without a false complexity error. Primitives well above their default resolution still return `ErrComplexityLimit`, now from the polygon budget with a message naming the fix rather than from the depth guard. Pathological or adversarial meshes still stop at a finite depth or the polygon budget. Deep valid inputs use more call-stack memory during BSP work.
