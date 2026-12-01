### Fixed

- `pkg/assets`: `Group.AddCustomSized` now reports parse errors from initial `LoadGroup` loads instead of ignoring them (#1549).
- `pkg/editor/editormcp`: `scene_edit` `remove_component` now reports `after: nil` and `changed: true` instead of treating the removed component as still present (#1549).
- `pkg/online/accounts/identity`: OIDC P-256 JWK parsing now validates coordinates via `ecdsa.ParseUncompressedPublicKey` instead of constructing deprecated raw `X`/`Y` fields (#1549).
