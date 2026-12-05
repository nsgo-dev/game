# Agent Note: Procedural sky color validation

Status: implemented

## Problem

Issue #3229 asks for procedural skies that render as a three-band gradient (top, horizon, ground) with an optional sun disk. The scene format already accepted `top`, `horizonCurve` and `sunDiskScale` on procedural skies but refused `horizon` and `ground`, so a procedural sky file could not describe its lower two bands at all.

## Decision

Accept `horizon` and `ground` on procedural skies with the same color parsing and the same defaults (`#a8b8c7`, `#2b2b2e`) as gradient skies. Keep `zenith` gradient-only, because a procedural sky names its upper color `top`, and allowing both would give one band two spellings. Solid color, HDR and physical skies still refuse all three gradient bands. The field comments, the published `scene.v4.json` schema and `docs/{en,zh}/render3d.md` say the fields are recorded for sky bakers and that the renderer does not read them yet.

## Alternatives considered

- Allowing the bands on every sky kind would hide authoring mistakes and break the kind-specific validation the rest of `validateSky` follows.
- Adding procedural-only names such as `procHorizon` would duplicate the gradient contract that `EffectiveHorizon` and `EffectiveGround` already serve.
- Allowing `zenith` on procedural skies as an alias for `top` would make the upper color ambiguous when both are set.

## Consequences

Procedural sky scene files can now specify their top, horizon and ground colors and round-trip byte-for-byte through `Parse` and `Encode`. This is only the format half of #3229: the render3d procedural baker, the `scenemodel` `buildEnvironment` case, image-based lighting and golden renders remain open under that issue, and until they land `scenemodel` still draws no sky for a procedural kind.
