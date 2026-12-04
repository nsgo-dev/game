# Agent Note: Remove duplicate scene3d query and parent APIs

Status: implemented

## Problem

`scene3d` exposed three frustum entry points and four parent-management entry points for overlapping operations. `CullFrustum` and `QueryFrustumVolume` accepted the same frustum value, while `Reparent` and `ReparentKeepWorld` duplicated `SetParent` with a boolean argument. Keeping aliases increases the API that must be documented and frozen when scene3d becomes stable.

## Decision

`Scene.CullFrustum` remains the frustum-value query and `Scene.QueryFrustum` remains the view-projection convenience method. `Scene.QueryFrustumVolume` is removed. `Node.SetParent(parent, keepWorld)` remains the sole reparenting method, and the duplicate `Reparent` and `ReparentKeepWorld` methods are removed. Internal helpers retain the two operation paths without exposing another public spelling.

## Alternatives considered

- Keep all aliases until scene3d is stable. This avoids a breaking change now, but freezes three equivalent query names and four parent names into the stable API.
- Keep `Reparent` and `ReparentKeepWorld` while removing `SetParent`. The dedicated names are readable, but callers need two methods to discover the `keepWorld` choice and the existing tests and docs already use `SetParent`.

## Consequences

The exported scene3d surface is smaller and has one documented spelling for each operation. Callers of the removed methods must migrate to `SetParent` or `CullFrustum`. This is a breaking change while scene3d remains experimental and is recorded in the changelog before promotion.

## Verification

`go tool nsgo test ./pkg/scene3d` passes all 46 tests. Repository search finds no remaining calls to the removed methods. English and Chinese scene3d guides describe the retained APIs.
